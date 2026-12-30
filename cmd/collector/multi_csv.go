package main

import (
	"errors"
	"io"
	"net/http"

	"ccapis.xyz/starletter/internal/scan"
)

// Use streaming multipart exclusively. ParseMultipartForm and FormFile
// would spool large exports to temporary files.
func scanFiles(w http.ResponseWriter, r *http.Request, year int, auto *scan.Result) (scan.Result, error) {
	const maxBody = scan.MaxCSVBytes + (1 << 20) // allow multipart framing
	if r.ContentLength > maxBody {
		return scan.Result{}, errors.New("所选 CSV 合计不能超过 1 GiB。")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	parts, err := r.MultipartReader()
	if err != nil {
		return scan.Result{}, errors.New("请重新选择要合并的 CSV 文件。")
	}
	return scan.ReadUsageCSVs(func() (io.Reader, error) {
		part, err := parts.NextRawPart()
		if err == io.EOF {
			return nil, io.EOF
		}
		if err != nil || part.FormName() != "files" || part.FileName() == "" || part.Header.Get("Content-Transfer-Encoding") != "" {
			return nil, errors.New("文件传输不完整或格式异常。请重新选择全部 CSV。")
		}
		return part, nil
	}, year, auto)
}
