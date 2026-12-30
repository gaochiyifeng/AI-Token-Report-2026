package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// Disable redirects to ensure a pairing code or batch cannot leave the
// configured HTTPS origin, even on temporary proxy maintenance pages.
var client = &http.Client{
	Timeout:       2 * time.Minute,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
}

var rejected = errors.New("未取得有效的导入回执")
var alreadyBound = errors.New("这台电脑已上传过 2026 年用量，重复上传不会计入。请先在网站删除原批次，再重新配对。")

func (a *app) send(ctx context.Context, action string, body any, token string, out any) error {
	var buf bytes.Buffer
	if action == "upload" {
		z := gzip.NewWriter(&buf)
		if json.NewEncoder(z).Encode(body) != nil || z.Close() != nil || buf.Len() > 64<<20 {
			return rejected
		}
	} else if json.NewEncoder(&buf).Encode(body) != nil {
		return rejected
	}
	req, err := http.NewRequestWithContext(ctx, "POST", site+apiRoot+action, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if action == "upload" {
		req.Header.Set("Content-Encoding", "gzip")
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if action == "upload" && res.StatusCode == http.StatusConflict {
		return alreadyBound
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(raw) > 65536 || res.StatusCode != 200 {
		return rejected
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(out) != nil || dec.Decode(new(any)) != io.EOF {
		return rejected
	}
	if status, ok := out.(*ai.Status); ok && len(status.Batches) == 0 {
		return rejected
	}
	return nil
}
