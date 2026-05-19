package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func russianDocsOCRURL() string {
	return strings.TrimRight(getenv("RUSSIAN_DOCS_OCR_URL", "http://passport-ocr-russian:8090"), "/")
}

func passportOCRTimeout() time.Duration {
	sec := 180
	if raw := strings.TrimSpace(os.Getenv("PASSPORT_OCR_TIMEOUT_SEC")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			sec = parsed
		}
	}
	return time.Duration(sec) * time.Second
}

type russianDocsOCRResponse struct {
	Extracted map[string]string `json:"extracted"`
	DocType   string            `json:"doc_type"`
	Error     string            `json:"error"`
}

func callRussianDocsOCR(mainBytes, regBytes []byte, mainName, regName string, hasRegistrationPage bool) (ClientInput, string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if err := writeMultipartFile(writer, "main_page", mainName, mainBytes); err != nil {
		return ClientInput{}, "", err
	}
	if hasRegistrationPage && len(regBytes) > 0 {
		if err := writeMultipartFile(writer, "registration_page", regName, regBytes); err != nil {
			return ClientInput{}, "", err
		}
	}
	_ = writer.WriteField("check_quality", "false")
	_ = writer.WriteField("img_size", "1500")
	if err := writer.Close(); err != nil {
		return ClientInput{}, "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), passportOCRTimeout())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, russianDocsOCRURL()+"/extract", body)
	if err != nil {
		return ClientInput{}, "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ClientInput{}, "", fmt.Errorf("сервис распознавания недоступен: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return ClientInput{}, "", err
	}
	if resp.StatusCode >= 400 {
		var errBody map[string]string
		_ = json.Unmarshal(raw, &errBody)
		if msg := strings.TrimSpace(errBody["error"]); msg != "" {
			return ClientInput{}, "", fmt.Errorf("%s", msg)
		}
		return ClientInput{}, "", fmt.Errorf("распознавание паспорта: статус %d", resp.StatusCode)
	}

	var payload russianDocsOCRResponse
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ClientInput{}, "", err
	}
	if strings.TrimSpace(payload.Error) != "" {
		return ClientInput{}, "", fmt.Errorf("%s", payload.Error)
	}
	extracted := mapRussianDocsExtracted(payload.Extracted)
	extracted.Address = firstNonEmpty(extracted.RegistrationAddress, extracted.Address)
	return extracted, payload.DocType, nil
}

func mapRussianDocsExtracted(fields map[string]string) ClientInput {
	return ClientInput{
		FirstName:           strings.TrimSpace(fields["first_name"]),
		LastName:            strings.TrimSpace(fields["last_name"]),
		Passport:            strings.TrimSpace(fields["passport"]),
		PassportIssuedBy:    strings.TrimSpace(fields["passport_issued_by"]),
		PassportIssueDate:   strings.TrimSpace(fields["passport_issue_date"]),
		RegistrationAddress: strings.TrimSpace(fields["registration_address"]),
		Address:             strings.TrimSpace(firstNonEmpty(fields["address"], fields["registration_address"])),
		BirthDate:           strings.TrimSpace(fields["birth_date"]),
	}
}

func writeMultipartFile(writer *multipart.Writer, field, filename string, data []byte) error {
	if filename == "" {
		filename = "image.jpg"
	}
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		return err
	}
	_, err = part.Write(data)
	return err
}
