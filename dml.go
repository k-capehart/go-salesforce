package salesforce

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/go-viper/mapstructure/v2"
)

type sObjectCollection struct {
	AllOrNone bool             `json:"allOrNone"`
	Records   []map[string]any `json:"records"`
}

func convertToMap(obj any, tagName string) (map[string]any, error) {
	var recordMap map[string]any
	if _, ok := obj.(map[string]any); ok {
		recordMap = obj.(map[string]any)
	} else {
		err := mapstructureDecode(obj, &recordMap, tagName)
		if err != nil {
			return nil, errors.New("issue decoding salesforce object, need a key value pair (custom struct or map)")
		}
	}
	return recordMap, nil
}

func convertToSliceOfMaps(obj any, tagName string) ([]map[string]any, error) {
	var recordMap []map[string]any
	if _, ok := obj.(map[string]any); ok {
		recordMap = obj.([]map[string]any)
	} else {
		err := mapstructureDecode(obj, &recordMap, tagName)
		if err != nil {
			return nil, errors.New("issue decoding salesforce object, need a key value pair (custom struct or map)")
		}
	}
	return recordMap, nil
}

func processSalesforceResponse(resp http.Response) ([]SalesforceResult, error) {
	results := []SalesforceResult{}
	responseData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	jsonError := json.Unmarshal(responseData, &results)
	if jsonError != nil {
		return nil, jsonError
	}

	return results, nil
}

func doBatchedRequestsForCollection(
	sf *Salesforce,
	method string,
	url string,
	batchSize int,
	recordMap []map[string]any,
) (SalesforceResults, error) {
	results := []SalesforceResult{}

	for len(recordMap) > 0 {
		var batch, remaining []map[string]any
		if len(recordMap) > batchSize {
			batch, remaining = recordMap[:batchSize], recordMap[batchSize:]
		} else {
			batch = recordMap
		}
		recordMap = remaining

		payload := sObjectCollection{
			AllOrNone: false,
			Records:   batch,
		}

		body, err := json.Marshal(payload)
		if err != nil {
			return SalesforceResults{Results: results}, err
		}

		resp, err := doRequest(sf.auth, sf.config, requestPayload{
			method:   method,
			uri:      url,
			content:  jsonType,
			body:     string(body),
			compress: sf.config.compressionHeaders,
		})
		if err != nil {
			return SalesforceResults{Results: results}, err
		}
		currentResults, err := processSalesforceResponse(*resp)
		if err != nil {
			return SalesforceResults{Results: results}, err
		}

		results = append(results, currentResults...)
	}

	for _, result := range results {
		if !result.Success {
			return SalesforceResults{Results: results, HasSalesforceErrors: true}, nil
		}
	}

	return SalesforceResults{Results: results}, nil
}

func decodeResponseBody(response *http.Response) (value SalesforceResult, err error) {
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			// If we don't already have an error, use the close error
			if err == nil {
				err = closeErr
			}
		}
	}()
	decoder := json.NewDecoder(response.Body)
	err = decoder.Decode(&value)
	return value, err
}

func checkForExternalIdInList(
	sObjectName string,
	fieldName string,
	recordMap []map[string]any,
) error {
	for i := range recordMap {
		recordMap[i]["attributes"] = map[string]string{"type": sObjectName}
		_, err := checkForExternalId(sObjectName, fieldName, recordMap[i])
		if err != nil {
			return err
		}
	}
	return nil
}

func checkForExternalId(
	sObjectName string,
	fieldName string,
	recordMap map[string]any,
) (any, error) {
	externalIdValue, ok := convertToString(recordMap[fieldName])
	if !ok || externalIdValue == "" {
		return nil, fmt.Errorf(
			"salesforce externalId: %s not found in %s data. make sure to append custom fields with '__c'",
			fieldName,
			sObjectName,
		)
	}
	return externalIdValue, nil
}

func convertToString(value any) (string, bool) {
	// Handle pointers
	v := reflect.Indirect(reflect.ValueOf(value))
	if !v.IsValid() {
		return "", false
	}
	value = v.Interface()
	switch typedValue := value.(type) {
	case int:
		if typedValue == 0 {
			return "", false
		}
		return strconv.Itoa(typedValue), true
	case int64:
		if typedValue == 0 {
			return "", false
		}
		return strconv.FormatInt(typedValue, 10), true
	case float64:
		if typedValue == 0 {
			return "", false
		}
		return strconv.FormatFloat(typedValue, 'f', -1, 64), true
	case string:
		return typedValue, true
	default:
		return "", false
	}
}

func doInsertOne(sf *Salesforce, sObjectName string, record any) (SalesforceResult, error) {
	recordMap, err := convertToMap(record, sf.config.tagName)
	if err != nil {
		return SalesforceResult{}, err
	}
	recordMap["attributes"] = map[string]string{"type": sObjectName}
	delete(recordMap, "Id")

	body, err := json.Marshal(recordMap)
	if err != nil {
		return SalesforceResult{}, err
	}

	resp, err := doRequest(sf.auth, sf.config, requestPayload{
		method:   http.MethodPost,
		uri:      "/sobjects/" + url.PathEscape(sObjectName),
		content:  jsonType,
		body:     string(body),
		compress: sf.config.compressionHeaders,
	})
	if err != nil {
		return SalesforceResult{}, err
	}

	data, err := decodeResponseBody(resp)
	if err != nil {
		fmt.Println("Error decoding: ", err)
		return SalesforceResult{}, err
	}

	return data, nil
}

func doUpdateOne(sf *Salesforce, sObjectName string, record any) error {
	recordMap, err := convertToMap(record, sf.config.tagName)
	if err != nil {
		return err
	}

	recordId, ok := recordMap["Id"].(string)
	if !ok || recordId == "" {
		return errors.New("salesforce id not found in object data")
	}

	recordMap["attributes"] = map[string]string{"type": sObjectName}
	delete(recordMap, "Id")

	body, err := json.Marshal(recordMap)
	if err != nil {
		return err
	}

	_, err = doRequest(sf.auth, sf.config, requestPayload{
		method:   http.MethodPatch,
		uri:      "/sobjects/" + url.PathEscape(sObjectName) + "/" + url.PathEscape(recordId),
		content:  jsonType,
		body:     string(body),
		compress: sf.config.compressionHeaders,
	})
	if err != nil {
		return err
	}

	return nil
}

// upsertOneUri builds the URI used to upsert a single record by external id.
// Every segment is escaped so that values containing characters such as "/",
// "?", "#" or "%" cannot alter the request path.
func upsertOneUri(sObjectName string, fieldName string, externalId string) string {
	return "/sobjects/" + url.PathEscape(sObjectName) +
		"/" + url.PathEscape(fieldName) +
		"/" + url.PathEscape(externalId)
}

func doUpsertOne(
	sf *Salesforce,
	sObjectName string,
	fieldName string,
	record any,
) (SalesforceResult, error) {
	recordMap, err := convertToMap(record, sf.config.tagName)
	if err != nil {
		return SalesforceResult{}, err
	}
	externalIdValue, err := checkForExternalId(sObjectName, fieldName, recordMap)
	if err != nil {
		return SalesforceResult{}, err
	}

	recordMap["attributes"] = map[string]string{"type": sObjectName}
	delete(recordMap, "Id")
	delete(recordMap, fieldName)

	body, err := json.Marshal(recordMap)
	if err != nil {
		return SalesforceResult{}, err
	}

	var uri string
	switch typedExternalId := externalIdValue.(type) {
	case int:
		uri = upsertOneUri(sObjectName, fieldName, strconv.Itoa(typedExternalId))
	case float64:
		uri = upsertOneUri(sObjectName, fieldName, strconv.FormatFloat(typedExternalId, 'f', -1, 64))
	case string:
		uri = upsertOneUri(sObjectName, fieldName, typedExternalId)
	default:
		return SalesforceResult{}, errors.New("external id should be a string or number")
	}

	resp, err := doRequest(sf.auth, sf.config, requestPayload{
		method:   http.MethodPatch,
		uri:      uri,
		content:  jsonType,
		body:     string(body),
		compress: sf.config.compressionHeaders,
	})
	if err != nil {
		return SalesforceResult{}, err
	}

	data, err := decodeResponseBody(resp)
	if err != nil {
		fmt.Println("Error decoding: ", err)
		return SalesforceResult{}, err
	}

	return data, nil
}

func doDeleteOne(sf *Salesforce, sObjectName string, record any) error {
	recordMap, err := convertToMap(record, sf.config.tagName)
	if err != nil {
		return err
	}

	recordId, ok := recordMap["Id"].(string)
	if !ok || recordId == "" {
		return errors.New("salesforce id not found in object data")
	}

	_, err = doRequest(sf.auth, sf.config, requestPayload{
		method:   http.MethodDelete,
		uri:      "/sobjects/" + url.PathEscape(sObjectName) + "/" + url.PathEscape(recordId),
		content:  jsonType,
		compress: sf.config.compressionHeaders,
	})
	if err != nil {
		return err
	}

	return nil
}

func doInsertCollection(
	sf *Salesforce,
	sObjectName string,
	records any,
	batchSize int,
) (SalesforceResults, error) {
	recordMap, err := convertToSliceOfMaps(records, sf.config.tagName)
	if err != nil {
		return SalesforceResults{}, err
	}
	for i := range recordMap {
		delete(recordMap[i], "Id")
		recordMap[i]["attributes"] = map[string]string{"type": sObjectName}
	}

	return doBatchedRequestsForCollection(
		sf,
		http.MethodPost,
		"/composite/sobjects/",
		batchSize,
		recordMap,
	)
}

func doUpdateCollection(
	sf *Salesforce,
	sObjectName string,
	records any,
	batchSize int,
) (SalesforceResults, error) {
	recordMap, err := convertToSliceOfMaps(records, sf.config.tagName)
	if err != nil {
		return SalesforceResults{}, err
	}
	for i := range recordMap {
		recordMap[i]["attributes"] = map[string]string{"type": sObjectName}
		recordId, ok := recordMap[i]["Id"].(string)
		if !ok || recordId == "" {
			return SalesforceResults{}, errors.New("salesforce id not found in object data")
		}
	}

	return doBatchedRequestsForCollection(
		sf,
		http.MethodPatch,
		"/composite/sobjects/",
		batchSize,
		recordMap,
	)
}

func doUpsertCollection(
	sf *Salesforce,
	sObjectName string,
	fieldName string,
	records any,
	batchSize int,
) (SalesforceResults, error) {
	recordMap, err := convertToSliceOfMaps(records, sf.config.tagName)
	if err != nil {
		return SalesforceResults{}, err
	}
	err = checkForExternalIdInList(sObjectName, fieldName, recordMap)
	if err != nil {
		return SalesforceResults{}, err
	}
	uri := "/composite/sobjects/" + url.PathEscape(sObjectName) + "/" + url.PathEscape(fieldName)
	return doBatchedRequestsForCollection(sf, http.MethodPatch, uri, batchSize, recordMap)
}

func doDeleteCollection(
	sf *Salesforce,
	sObjectName string,
	records any,
	batchSize int,
) (SalesforceResults, error) {
	recordMap, err := convertToSliceOfMaps(records, sf.config.tagName)
	if err != nil {
		return SalesforceResults{}, err
	}

	// we want to verify that ids are present before we start deleting
	batchedIds := []string{}
	for len(recordMap) > 0 {
		var batch, remaining []map[string]any
		if len(recordMap) > batchSize {
			batch, remaining = recordMap[:batchSize], recordMap[batchSize:]
		} else {
			batch = recordMap
		}
		recordMap = remaining

		var ids string
		for i := range batch {
			batch[i]["attributes"] = map[string]string{"type": sObjectName}
			recordId, ok := batch[i]["Id"].(string)
			if !ok || recordId == "" {
				return SalesforceResults{}, errors.New("salesforce id not found in object data")
			}
			if i == len(batch)-1 {
				ids = ids + url.QueryEscape(recordId)
			} else {
				ids = ids + url.QueryEscape(recordId) + ","
			}
		}
		batchedIds = append(batchedIds, ids)
	}

	results := []SalesforceResult{}

	for i := range batchedIds {
		resp, err := doRequest(sf.auth, sf.config, requestPayload{
			method:   http.MethodDelete,
			uri:      "/composite/sobjects/?ids=" + batchedIds[i] + "&allOrNone=false",
			content:  jsonType,
			compress: sf.config.compressionHeaders,
		})
		if err != nil {
			return SalesforceResults{Results: results}, err
		}
		currentResults, err := processSalesforceResponse(*resp)
		if err != nil {
			return SalesforceResults{Results: results}, err
		}

		results = append(results, currentResults...)
	}

	for _, result := range results {
		if !result.Success {
			return SalesforceResults{Results: results, HasSalesforceErrors: true}, nil
		}
	}

	return SalesforceResults{Results: results}, nil
}

func mapstructureDecode(input any, output any, tagName string) error {
	config := &mapstructure.DecoderConfig{
		Metadata: nil,
		Result:   output,
		// mapstructure is included here to maintain strict backwards compatibility, even though there was no
		// documentation that this tag was supported. It should be removed in the next major version.
		TagName: tagName + ",mapstructure",
		// https://developer.salesforce.com/docs/atlas.en-us.api_rest.meta/api_rest/intro_valid_date_formats.htm
		DecodeHook: StringToTimeHookFunc("2006-01-02T15:04:05.000-0700"),
	}

	decoder, err := mapstructure.NewDecoder(config)
	if err != nil {
		return err
	}

	return decoder.Decode(input)
}

func StringToTimeHookFunc(layout string) mapstructure.DecodeHookFunc {
	return func(f reflect.Type, t reflect.Type, data any) (any, error) {
		if t == reflect.TypeOf(time.Time{}) {
			str, ok := data.(string)
			if !ok {
				return data, nil
			}
			if str == "" {
				return time.Time{}, nil
			}
			return time.Parse(layout, str)
		}
		if t == reflect.TypeOf((*time.Time)(nil)) {
			str, ok := data.(string)
			if !ok {
				return data, nil
			}
			if str == "" {
				return nil, nil
			}
			parsedTime, err := time.Parse(layout, str)
			if err != nil {
				return nil, err
			}
			return &parsedTime, nil
		}
		return data, nil
	}
}
