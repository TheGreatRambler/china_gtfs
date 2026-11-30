package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

// Translate translates the given texts with the Google Translate API.
// The API key is read from the GOOGLE_TRANSLATE_API_KEY environment variable.
func Translate(texts []string, source string, target string) ([]string, error) {
	post_contents := map[string]interface{}{
		"q":      texts,
		"source": source,
		"target": target,
		"format": "text",
	}
	post_body, err := json.Marshal(post_contents)
	if err != nil {
		return []string{}, nil
	}

	// Make translate request
	translate_resp, err := http.Post(fmt.Sprintf("https://translation.googleapis.com/language/translate/v2?key=%s", os.Getenv("GOOGLE_TRANSLATE_API_KEY")), "application/json", bytes.NewReader(post_body))
	if err != nil {
		return []string{}, nil
	}
	defer translate_resp.Body.Close()

	translate_body, err := io.ReadAll(translate_resp.Body)
	if err != nil {
		return []string{}, nil
	}

	// JSON parse the result
	translate_body_json := struct {
		Data struct {
			Translations []struct {
				TranslatedText string `json:"translatedText"`
			} `json:"translations"`
		} `json:"data"`
	}{}
	err = json.Unmarshal(translate_body, &translate_body_json)
	if err != nil {
		return []string{}, nil
	}

	// Map to array of translated texts
	translated_texts := make([]string, len(translate_body_json.Data.Translations))
	for i, translation := range translate_body_json.Data.Translations {
		translated_texts[i] = translation.TranslatedText
	}

	return translated_texts, nil
}

// DetectLanguage detects the language of a text with the Google Translate API.
// The API key is read from the GOOGLE_TRANSLATE_API_KEY environment variable.
func DetectLanguage(text string) (string, error) {
	post_contents := map[string]interface{}{
		"q": text,
	}
	post_body, err := json.Marshal(post_contents)
	if err != nil {
		return "", err
	}

	// Make language detection request
	resp, err := http.Post(fmt.Sprintf("https://translation.googleapis.com/language/translate/v2/detect?key=%s", os.Getenv("GOOGLE_TRANSLATE_API_KEY")), "application/json", bytes.NewReader(post_body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// Parse JSON response
	var detectResp struct {
		Data struct {
			Detections [][]struct {
				Language string `json:"language"`
			} `json:"detections"`
		} `json:"data"`
	}
	err = json.Unmarshal(body, &detectResp)
	if err != nil {
		return "", err
	}

	// Return the detected language
	if len(detectResp.Data.Detections) > 0 && len(detectResp.Data.Detections[0]) > 0 {
		return detectResp.Data.Detections[0][0].Language, nil
	}

	return "", fmt.Errorf("no language detected")
}
