package rspamc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
)

type Client struct {
	checkURL  string
	hamURL    string
	spamURL   string
	logger    *slog.Logger
	password  string
	deliverTo string
}

func New(logger *slog.Logger, url, password, imapUser string) *Client {
	return &Client{
		checkURL:  url + "/checkv2",
		hamURL:    url + "/learnham",
		spamURL:   url + "/learnspam",
		logger:    logger.WithGroup("rspamc").With("server", url),
		password:  password,
		deliverTo: imapUser,
	}
}

func (c *Client) logReq(ctx context.Context, req *http.Request) {
	if !c.logger.Enabled(ctx, slog.LevelDebug) {
		return
	}

	reqDump, err := httputil.DumpRequestOut(req, true)
	if err != nil {
		c.logger.Warn("converting http request to printable representation failed", "error", err)
		return
	}

	c.logger.Debug("sending http-request (password hdr is omitted from msg)", "request", string(reqDump))
}

func (c *Client) logResp(ctx context.Context, resp *http.Response) {
	if !c.logger.Enabled(ctx, slog.LevelDebug) {
		return
	}

	respDump, err := httputil.DumpResponse(resp, true)
	if err != nil {
		c.logger.Warn(
			"converting http response to printable representation failed",
			"error", err,
		)
		return
	}

	c.logger.Debug("received http-response", "response", string(respDump))
}

func (c *Client) sendRequest(ctx context.Context, url string, msg io.Reader, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, msg)
	if err != nil {
		return nil
	}

	c.logReq(ctx, req)

	req.Header.Add("password", c.password)
	if c.deliverTo != "" {
		req.Header.Add("Deliver-To", c.deliverTo)
	}

	// TODO: use custom client with configured timeouts
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}

	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512*1024))
		_ = resp.Body.Close()
	}()

	c.logResp(ctx, resp)

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode >= 200 && resp.StatusCode <= 300 {
			return nil
		}

		return fmt.Errorf("request failed with status: %s", resp.Status)
	}

	const contentTypeJSON = "application/json"
	ctype := resp.Header.Get("Content-Type")
	if ctype != contentTypeJSON {
		return fmt.Errorf("got response with content-type: %q, expecting: %q", ctype, contentTypeJSON)
	}

	c.logResp(ctx, resp)

	err = json.NewDecoder(resp.Body).Decode(result)
	if err != nil {
		return err
	}

	return nil
}

func (c *Client) Check(ctx context.Context, msg io.Reader) (*CheckResult, error) {
	var result CheckResult
	// wrap in NopCloser to prevent that http.NewRequest closes the reader,
	// it is not responsible for closing it, the caller is
	err := c.sendRequest(ctx, c.checkURL, io.NopCloser(msg), &result)
	if err != nil {
		return nil, err
	}
	return &result, err
}

func (c *Client) Ham(ctx context.Context, msg io.Reader) error {
	// resp code 208 == already learned, returns a json with an "error"
	// field
	return c.sendRequest(ctx, c.hamURL, msg, nil)
}

func (c *Client) Spam(ctx context.Context, msg io.Reader) error {
	return c.sendRequest(ctx, c.spamURL, msg, nil)
}

type CheckResult struct {
	Action    string             `json:"action"`
	Score     float32            `json:"score"`
	IsSkipped bool               `json:"is_skipped"`
	Symbols   map[string]*Symbol `json:"symbols"`
	Subject   string             `json:"subject,omitempty"`
}

// https://docs.rspamd.com/developers/protocol#protocol-basics
type Symbol struct {
	Name  string  `json:"name"`
	Score float32 `json:"score"`
}
