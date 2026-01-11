package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"time"
)

// jmfTemplate is the JMF XML message that will wrap the JDF submission.
// It uses Sprintf placeholders for:
// 1. TimeStamp
// 2. Message ID
// 3. Content ID (cid) of the JDF file
// This should really use an XML library to build the structure, but for simplicity we use string formatting here.
// However I have had problems with Go's XML libraries and namespaces in the past.
const jmfTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<JMF xmlns="http://www.CIP4.org/JDFSchema_1_1" SenderID="GoJDFSubmitter" TimeStamp="%s" Version="1.7" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <Command ID="%s" Type="SubmitQueueEntry" xsi:type="CommandSubmitQueueEntry">
    <QueueSubmissionParams URL="cid:%s" Hold="true"/>
  </Command>
</JMF>
`

func main() {
	// 1. Define and parse command-line flags
	printerURL := flag.String("url", "", "The URL of the printer's JMF endpoint (required) eg http://printer:8010/jmf")
	jdfFilePath := flag.String("jdf", "", "The path to the JDF file to submit (required)")
	flag.Parse()

	// 2. Validate inputs
	if *printerURL == "" || *jdfFilePath == "" {
		fmt.Println("Error: Both -url and -jdf flags are required.")
		flag.Usage()
		os.Exit(1)
	}

	// 3. Call the submission function
	fmt.Printf("Attempting to submit '%s' to '%s'...\n", *jdfFilePath, *printerURL)
	err := submitJDF(*printerURL, *jdfFilePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Submission failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Successfully submitted JDF file.")
}

// submitJDF handles the file reading and multipart HTTP POST request
func submitJDF(url, jdfPath string) error {
	// 1. Read the JDF file from disk
	jdfData, err := os.ReadFile(jdfPath)
	if err != nil {
		return fmt.Errorf("failed to read JDF file (%s): %w", jdfPath, err)
	}

	// 2. Create the dynamic JMF message
	jmfTimestamp := time.Now().UTC().Format(time.RFC3339)
	jmfMessageID := fmt.Sprintf("cmd_%d", time.Now().UnixNano())
	jdfContentID := fmt.Sprintf("jdf-file-%d@golang-cli", time.Now().UnixNano())

	jmfXML := fmt.Sprintf(jmfTemplate, jmfTimestamp, jmfMessageID, jdfContentID)

	// 3. Create the multipart HTTP body
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)

	// -- Part 0: The header
	// Set headers for the overall multipart message
	// Not really a part, but needed for correct formatting, otherwise some servers may reject it
	preamble := "Content-Type: multipart/related; boundary=\"" + writer.Boundary() + "\"\r\nMIME-Version: 1.0\r\n\r\n"
	body.WriteString(preamble)

	// --- Part 1: The JMF Command ---
	// Set headers for the JMF part
	h1 := make(textproto.MIMEHeader)
	h1.Set("Content-Type", "application/vnd.cip4-jmf+xml")
	h1.Set("MIME-Version", "1.0")
	h1.Set("Content-ID", "file1")
	h1.Set("Content-Disposition", "Inline")
	part1, err := writer.CreatePart(h1)
	if err != nil {
		return fmt.Errorf("failed to create JMF part: %w", err)
	}
	_, err = part1.Write([]byte(jmfXML))
	if err != nil {
		return fmt.Errorf("failed to write JMF data: %w", err)
	}

	// --- Part 2: The JDF File ---
	// Set headers for the JDF part
	h2 := make(textproto.MIMEHeader)
	h2.Set("Content-Type", "application/vnd.cip4-jdf+xml")
	h2.Set("Content-ID", fmt.Sprintf("%s", jdfContentID)) // Note: Content-ID needs angle brackets
	h2.Set("Content-Disposition", fmt.Sprintf("Inline; filename=\"%s\"", filepath.Base(jdfPath)))

	part2, err := writer.CreatePart(h2)
	if err != nil {
		return fmt.Errorf("failed to create JDF part: %w", err)
	}
	_, err = part2.Write(jdfData)
	if err != nil {
		return fmt.Errorf("failed to write JDF data: %w", err)
	}

	// Close the multipart writer
	if err = writer.Close(); err != nil {
		return fmt.Errorf("failed to close multipart writer: %w", err)
	}

	// 4. Create and send the HTTP POST request
	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	//write the body to a file for inspection
	//os.WriteFile("debug_multipart_body.mjm", body.Bytes(), 0644)

	// Set the main Content-Type header for the multipart request
	// This includes the boundary string.
	//req.Header.Set("Content-Type", writer.FormDataContentType())
	contentType := fmt.Sprintf("multipart/related; boundary=%s", writer.Boundary())
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("MIME-Version", "1.0") // Add MIME-Version header

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send HTTP request: %w", err)
	}
	defer resp.Body.Close()

	// 5. Check the printer's response
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("printer returned non-OK status: %s\nResponse Body: %s", resp.Status, string(respBody))
	}

	// Print the response from the printer
	fmt.Println("--- Printer Response ---")
	fmt.Println(string(respBody))
	fmt.Println("------------------------")

	return nil
}
