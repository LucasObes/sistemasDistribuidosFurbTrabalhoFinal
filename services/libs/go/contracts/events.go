// Package contracts espelha em Go os JSON Schemas de contracts/events.
package contracts

import "errors"

const (
	TypeQuotaRequested  = "QuotaRequested"
	TypeQuotaReserved   = "QuotaReserved"
	TypeQuotaRejected   = "QuotaRejected"
	TypeScanRequested   = "ScanRequested"
	TypeVideoScanned    = "VideoScanned"
	TypeVideoPublished  = "VideoPublished"
	TypeVideoRejected   = "VideoRejected"
	TypeImportRequested = "ImportRequested"
)

// Resultados possíveis do scan. ERROR é tratado como falha (fail-closed).
const (
	ScanClean    = "CLEAN"
	ScanInfected = "INFECTED"
	ScanError    = "ERROR"
)

// Motivos de rejeição de um vídeo.
const (
	ReasonQuotaExceeded  = "QUOTA_EXCEEDED"
	ReasonVirusFound     = "VIRUS_FOUND"
	ReasonScanError      = "SCAN_ERROR"
	ReasonScanTimeout    = "SCAN_TIMEOUT"
	ReasonReviewRejected = "REVIEW_REJECTED"
)

type QuotaRequested struct {
	VideoID string `json:"videoId"`
	UserID  int64  `json:"userId"`
}

func (p QuotaRequested) Validate() error { return requireVideoAndUser(p.VideoID, p.UserID) }

type QuotaReserved struct {
	VideoID string `json:"videoId"`
	UserID  int64  `json:"userId"`
}

func (p QuotaReserved) Validate() error { return requireVideoAndUser(p.VideoID, p.UserID) }

type QuotaRejected struct {
	VideoID string `json:"videoId"`
	UserID  int64  `json:"userId"`
	Reason  string `json:"reason"`
}

func (p QuotaRejected) Validate() error { return requireVideoAndUser(p.VideoID, p.UserID) }

type ScanRequested struct {
	VideoID string `json:"videoId"`
	Bucket  string `json:"bucket"`
	Key     string `json:"key"`
}

func (p ScanRequested) Validate() error {
	if p.VideoID == "" || p.Bucket == "" || p.Key == "" {
		return errors.New("videoId, bucket and key are required")
	}

	return nil
}

type VideoScanned struct {
	VideoID   string `json:"videoId"`
	Result    string `json:"result"`
	Detail    string `json:"detail,omitempty"`
	ScannerID string `json:"scannerId,omitempty"`
}

func (p VideoScanned) Validate() error {
	if p.VideoID == "" {
		return errors.New("videoId is required")
	}

	switch p.Result {
	case ScanClean, ScanInfected, ScanError:
		return nil
	}

	return errors.New("result must be CLEAN, INFECTED or ERROR")
}

type VideoPublished struct {
	VideoID   string `json:"videoId"`
	OwnerID   int64  `json:"ownerId"`
	OwnerName string `json:"ownerName"`
	Title     string `json:"title"`
}

type VideoRejected struct {
	VideoID string `json:"videoId"`
	OwnerID int64  `json:"ownerId"`
	Title   string `json:"title"`
	Reason  string `json:"reason"`
	Detail  string `json:"detail,omitempty"`
}

// ImportRequested: pedido de importação do YouTube. A API do importer publica e os
// workers do importer consomem (a fila desacopla o 202 do download demorado).
type ImportRequested struct {
	ImportID  string `json:"importId"`
	URL       string `json:"url"`
	OwnerID   int64  `json:"ownerId"`
	OwnerName string `json:"ownerName"`
	Title     string `json:"title,omitempty"`
}

func (p ImportRequested) Validate() error {
	if p.ImportID == "" || p.URL == "" || p.OwnerID <= 0 || p.OwnerName == "" {
		return errors.New("importId, url, ownerId and ownerName are required")
	}

	return nil
}

func requireVideoAndUser(videoID string, userID int64) error {
	if videoID == "" || userID <= 0 {
		return errors.New("videoId and userId are required")
	}

	return nil
}
