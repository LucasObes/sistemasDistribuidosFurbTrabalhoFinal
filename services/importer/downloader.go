package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Downloader interface {
	Download(context.Context, string, string, string, func(float64)) (string, string, error)
}

type YTDLPDownloader struct {
	maxFilesize string
	log         *slog.Logger
}

func NewYTDLPDownloader(maxFilesize string, log *slog.Logger) *YTDLPDownloader {
	return &YTDLPDownloader{maxFilesize: maxFilesize, log: log}
}

var percentRe = regexp.MustCompile(`([\d.]+)%`)

// download roda o yt-dlp: "bv*+ba/b" = melhor vídeo + melhor áudio (sem limite de
// resolução), juntados pelo ffmpeg num .mp4. Devolve o caminho do arquivo e o título.
func (d *YTDLPDownloader) Download(ctx context.Context, importID, url, dir string, progress func(float64)) (file, title string, err error) {
	cmd := exec.CommandContext(ctx, "yt-dlp",
		"-f", "bv*+ba/b", "--merge-output-format", "mp4",
		"--no-playlist", "--max-filesize", d.maxFilesize,
		"-o", filepath.Join(dir, "%(id)s.%(ext)s"),
		"--no-simulate", "--newline", "--progress",
		"--progress-template", "download:PROGRESS %(progress._percent_str)s",
		"--print", "after_move:TITLE %(title)s",
		"--print", "after_move:FILE %(filepath)s",
		"--", url)
	out, pw := io.Pipe()
	defer out.Close()
	cmd.Stdout, cmd.Stderr = pw, pw

	if err := cmd.Start(); err != nil {
		return "", "", fmt.Errorf("yt-dlp não iniciou: %w", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); pw.Close() }()

	var lastMsg string
	lastUpdate := time.Now()
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())

		switch {
		case strings.HasPrefix(line, "PROGRESS "):
			if m := percentRe.FindStringSubmatch(line); m != nil && time.Since(lastUpdate) > 2*time.Second {
				pct, _ := strconv.ParseFloat(m[1], 32)
				progress(pct)
				lastUpdate = time.Now()
			}

		case strings.HasPrefix(line, "TITLE "):
			title = strings.TrimPrefix(line, "TITLE ")
		case strings.HasPrefix(line, "FILE "):
			file = strings.TrimPrefix(line, "FILE ")
		case line != "":
			lastMsg = line

			if strings.HasPrefix(line, "ERROR") || strings.HasPrefix(line, "WARNING") {
				d.log.Info("yt-dlp", "importId", importID, "msg", line)
			}
		}
	}

	if err := sc.Err(); err != nil {
		_ = cmd.Process.Kill()
		<-done
		return "", "", fmt.Errorf("read downloader output: %w", err)
	}

	if err := <-done; err != nil {
		if ctx.Err() != nil {
			return "", "", fmt.Errorf("download cancelado: %w", ctx.Err())
		}

		return "", "", permanentError{"yt-dlp: " + lastMsg}
	}

	if file == "" {
		// ex.: vídeo maior que IMPORT_MAX_FILESIZE (o yt-dlp pula sem erro)
		return "", "", permanentError{"nenhum arquivo baixado: " + lastMsg}
	}

	return file, title, nil
}
