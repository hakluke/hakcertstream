package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
)

const defaultCertStreamURL = "wss://certstream.calidog.io"

func main() {
	certStreamURL := flag.String("url", defaultCertStreamURL, "CertStream WebSocket URL")
	flag.Parse()

	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()

	// The false flag specifies that we want heartbeat messages.
	stream, errStream := certStreamEventStream(*certStreamURL, false)
	for {
		select {
		case jq := <-stream:
			domains, err := jq.ArrayOfStrings("data", "leaf_cert", "all_domains")
			if err != nil {
				fmt.Fprintln(os.Stderr, "Error decoding json", err)
			} else {
				if err := writeDomains(w, domains); err != nil {
					fmt.Fprintln(os.Stderr, "Error writing output", err)
				}
			}
		case err := <-errStream:
			fmt.Fprintln(os.Stderr, "Stream error", err)
		}
	}
}

func writeDomains(w *bufio.Writer, domains []string) error {
	for _, domain := range domains {
		if _, err := fmt.Fprintln(w, strings.Replace(domain, "*.", "", 1)); err != nil {
			return err
		}
		if err := w.Flush(); err != nil {
			return err
		}
	}
	return nil
}
