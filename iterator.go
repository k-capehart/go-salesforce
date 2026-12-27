package salesforce

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jszwec/csvutil"
)

type IteratorJob interface {
	Next() bool
	Error() error
	Decode(any) error
}

type bulkJobQueryIterator struct {
	NumberOfRecords int    `json:"Sforce-Numberofrecords"`
	Locator         string `json:"Sforce-Locator"`
	auth            *authentication
	uri             string
	err             error
	reader          io.ReadCloser
	config          *configuration
}

func newBulkJobQueryIterator(sf *Salesforce, bulkJobId string) (*bulkJobQueryIterator, error) {
	pollErr := waitForJobResults(sf, bulkJobId, queryJobType, (time.Second / 2))
	if pollErr != nil {
		return nil, pollErr
	}
	return &bulkJobQueryIterator{
		auth:   sf.auth,
		uri:    "/jobs/query/" + url.PathEscape(bulkJobId) + "/results",
		config: sf.config,
	}, nil
}

func (it *bulkJobQueryIterator) Next() bool {
	if it.reader != nil {
		it.err = it.reader.Close()
		if it.Locator == "" {
			return false
		}
	}
	uri := it.uri
	uri = addParametersToBulkQueryURI(uri, it.Locator, it.config.bulkQueryMaxRecords)
	resp, err := doRequest(
		it.auth,
		it.config,
		requestPayload{
			method:   http.MethodGet,
			uri:      uri,
			content:  jsonType,
			compress: it.config.compressionHeaders,
		},
	)
	if err != nil {
		it.err = err
		return false
	}
	it.reader = resp.Body

	it.NumberOfRecords, _ = strconv.Atoi(resp.Header["Sforce-Numberofrecords"][0])
	if resp.Header["Sforce-Locator"][0] != "null" {
		it.Locator = resp.Header["Sforce-Locator"][0]
	} else {
		it.Locator = ""
	}

	return true
}

func (it *bulkJobQueryIterator) Decode(val any) error {
	dec, err := csvutil.NewDecoder(csv.NewReader(it.reader))
	if err != nil {
		return fmt.Errorf("NewDecoder: %w", err)
	}

	dec.Tag = it.config.tagName

	if err := dec.Decode(val); err != nil && err != io.EOF {
		return fmt.Errorf("Decode: %w", err)
	}
	return nil
}

func (it *bulkJobQueryIterator) Error() error {
	return it.err
}
