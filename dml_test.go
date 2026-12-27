package salesforce

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func Test_convertToMap(t *testing.T) {
	type account struct {
		Id   string
		Name string
	}
	type args struct {
		obj any
	}
	tests := []struct {
		name    string
		args    args
		want    map[string]any
		wantErr bool
	}{
		{
			name: "convert_account_to_map",
			args: args{obj: account{
				Id:   "1234",
				Name: "test account",
			}},
			want: map[string]any{
				"Id":   "1234",
				"Name": "test account",
			},
			wantErr: false,
		},
		{
			name:    "convert_fail",
			args:    args{obj: 1},
			want:    nil,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := convertToMap(tt.args.obj, "salesforce")
			if (err != nil) != tt.wantErr {
				t.Errorf("convertToMap() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("convertToMap() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_convertToSliceOfMaps(t *testing.T) {
	type account struct {
		Id   string
		Name string
	}
	type args struct {
		obj any
	}
	tests := []struct {
		name    string
		args    args
		want    []map[string]any
		wantErr bool
	}{
		{
			name: "convert_account_slice_to_slice_of_maps",
			args: args{obj: []account{
				{
					Id:   "1234",
					Name: "test account 1",
				},
				{
					Id:   "5678",
					Name: "test account 2",
				},
			}},
			want: []map[string]any{
				{
					"Id":   "1234",
					"Name": "test account 1",
				},
				{
					"Id":   "5678",
					"Name": "test account 2",
				},
			},
			wantErr: false,
		},
		{
			name:    "convert_fail",
			args:    args{obj: 1},
			want:    nil,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := convertToSliceOfMaps(tt.args.obj, "salesforce")
			if (err != nil) != tt.wantErr {
				t.Errorf("convertToSliceOfMaps() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("convertToSliceOfMaps() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_processSalesforceResponse(t *testing.T) {
	message := []SalesforceErrorMessage{{
		Message:    "example error",
		StatusCode: "500",
		Fields:     []string{"Name: bad name"},
	}}
	exampleResult := []SalesforceResult{{
		Id:      "12345",
		Errors:  message,
		Success: false,
	}}
	jsonBody, _ := json.Marshal(exampleResult)
	body := io.NopCloser(bytes.NewReader(jsonBody))
	httpResp := http.Response{
		Status:     fmt.Sprint(http.StatusInternalServerError),
		StatusCode: http.StatusInternalServerError,
		Body:       body,
	}
	badHttpResp := http.Response{
		Status:     fmt.Sprint(http.StatusInternalServerError),
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader("")),
	}
	type args struct {
		resp http.Response
	}
	tests := []struct {
		name    string
		args    args
		want    []SalesforceResult
		wantErr bool
	}{
		{
			name: "success",
			args: args{
				resp: httpResp,
			},
			want:    exampleResult,
			wantErr: false,
		},
		{
			name: "bad_data",
			args: args{
				resp: badHttpResp,
			},
			want:    nil,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := processSalesforceResponse(tt.args.resp)
			if err != nil != tt.wantErr {
				t.Errorf("processSalesforceResponse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("processSalesforceResponse() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_doBatchedRequestsForCollection(t *testing.T) {
	server, sfAuth := setupTestServer([]SalesforceResult{{Success: true}}, http.StatusOK)
	defer server.Close()

	badReqServer, badReqSfAuth := setupTestServer([]SalesforceResult{}, http.StatusBadRequest)
	defer badReqServer.Close()

	sfResultWithErr := []SalesforceResult{{
		Id: "1234",
		Errors: []SalesforceErrorMessage{{
			Message:    "error",
			StatusCode: "400",
		}},
		Success: false,
	}}

	sfErrorServer, sfErrorSfAuth := setupTestServer(sfResultWithErr, http.StatusOK)
	defer sfErrorServer.Close()

	type args struct {
		sf        *Salesforce
		method    string
		url       string
		batchSize int
		recordMap []map[string]any
	}
	tests := []struct {
		name    string
		args    args
		want    SalesforceResults
		wantErr bool
	}{
		{
			name: "single_record",
			args: args{
				sf:        buildSalesforceStruct(&sfAuth),
				method:    http.MethodPost,
				url:       "",
				batchSize: 200,
				recordMap: []map[string]any{
					{
						"Name": "test record 1",
					},
				},
			},
			want: SalesforceResults{
				Results:             []SalesforceResult{{Success: true}},
				HasSalesforceErrors: false,
			},
			wantErr: false,
		},
		{
			name: "multiple_batches",
			args: args{
				sf:        buildSalesforceStruct(&sfAuth),
				method:    http.MethodPost,
				url:       "",
				batchSize: 1,
				recordMap: []map[string]any{
					{
						"Name": "test record 1",
					},
					{
						"Name": "test record 2",
					},
				},
			},
			want: SalesforceResults{
				Results:             []SalesforceResult{{Success: true}, {Success: true}},
				HasSalesforceErrors: false,
			},
			wantErr: false,
		},
		{
			name: "bad_request",
			args: args{
				sf:        buildSalesforceStruct(&badReqSfAuth),
				method:    http.MethodPost,
				url:       "",
				batchSize: 1,
				recordMap: []map[string]any{
					{
						"Name": "test record 1",
					},
				},
			},
			want:    SalesforceResults{Results: []SalesforceResult{}},
			wantErr: true,
		},
		{
			name: "salesforce_error",
			args: args{
				sf:        buildSalesforceStruct(&sfErrorSfAuth),
				method:    http.MethodPost,
				url:       "",
				batchSize: 1,
				recordMap: []map[string]any{
					{
						"Name": "test record 1",
					},
				},
			},
			want: SalesforceResults{
				Results:             sfResultWithErr,
				HasSalesforceErrors: true,
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := doBatchedRequestsForCollection(
				tt.args.sf,
				tt.args.method,
				tt.args.url,
				tt.args.batchSize,
				tt.args.recordMap,
			)
			if (err != nil) != tt.wantErr {
				t.Errorf("doBatchedRequestsForCollection() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("doBatchedRequestsForCollection() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_doInsertOne(t *testing.T) {
	type account struct {
		Name string
	}

	successfulResult := SalesforceResult{
		Id:      "1234",
		Errors:  []SalesforceErrorMessage{},
		Success: true,
	}

	server, sfAuth := setupTestServer(successfulResult, http.StatusCreated)
	defer server.Close()

	badReqServer, badReqSfAuth := setupTestServer("", http.StatusBadRequest)
	defer badReqServer.Close()

	type args struct {
		sf          *Salesforce
		sObjectName string
		record      any
	}
	tests := []struct {
		name    string
		args    args
		want    SalesforceResult
		wantErr bool
	}{
		{
			name: "successful_insert",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				record: account{
					Name: "test account",
				},
			},
			want:    successfulResult,
			wantErr: false,
		},
		{
			name: "bad_request",
			args: args{
				sf:          buildSalesforceStruct(&badReqSfAuth),
				sObjectName: "Account",
				record: account{
					Name: "test account",
				},
			},
			want:    SalesforceResult{},
			wantErr: true,
		},
		{
			name: "bad_data",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				record:      "1",
			},
			want:    SalesforceResult{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := doInsertOne(tt.args.sf, tt.args.sObjectName, tt.args.record)
			if (err != nil) != tt.wantErr {
				t.Errorf("doInsertOne() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("doInsertOne() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_doUpdateOne(t *testing.T) {
	type account struct {
		Id   string
		Name string
	}

	server, sfAuth := setupTestServer("", http.StatusNoContent)
	defer server.Close()

	badReqServer, badReqSfAuth := setupTestServer("", http.StatusBadRequest)
	defer badReqServer.Close()

	type args struct {
		sf          *Salesforce
		sObjectName string
		record      any
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "successful_update",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				record: account{
					Id:   "1234",
					Name: "test account",
				},
			},
			wantErr: false,
		},
		{
			name: "bad_request",
			args: args{
				sf:          buildSalesforceStruct(&badReqSfAuth),
				sObjectName: "Account",
				record: account{
					Id:   "1234",
					Name: "test account",
				},
			},
			wantErr: true,
		},
		{
			name: "bad_data",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				record:      "1",
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := doUpdateOne(tt.args.sf, tt.args.sObjectName, tt.args.record); (err != nil) != tt.wantErr {
				t.Errorf("doUpdateOne() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_doUpsertOne(t *testing.T) {
	type account struct {
		ExternalId__c string
		Name          string
	}

	successfulResult := SalesforceResult{
		Id:      "1234",
		Errors:  []SalesforceErrorMessage{},
		Success: true,
	}

	server, sfAuth := setupTestServer(successfulResult, http.StatusOK)
	defer server.Close()

	badReqServer, badReqSfAuth := setupTestServer("", http.StatusBadRequest)
	defer badReqServer.Close()

	type args struct {
		sf          *Salesforce
		sObjectName string
		fieldName   string
		record      any
	}
	tests := []struct {
		name    string
		args    args
		want    SalesforceResult
		wantErr bool
	}{
		{
			name: "successful_upsert",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				fieldName:   "ExternalId__c",
				record: account{
					ExternalId__c: "1234",
					Name:          "test account",
				},
			},
			want:    successfulResult,
			wantErr: false,
		},
		{
			name: "bad_request",
			args: args{
				sf:          buildSalesforceStruct(&badReqSfAuth),
				sObjectName: "Account",
				fieldName:   "ExternalId__c",
				record: account{
					ExternalId__c: "1234",
					Name:          "test account",
				},
			},
			want:    SalesforceResult{},
			wantErr: true,
		},
		{
			name: "bad_data",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				fieldName:   "ExternalId__c",
				record:      "1",
			},
			want:    SalesforceResult{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := doUpsertOne(
				tt.args.sf,
				tt.args.sObjectName,
				tt.args.fieldName,
				tt.args.record,
			)
			if (err != nil) != tt.wantErr {
				t.Errorf("doUpsertOne() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("doUpsertOne() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_doDeleteOne(t *testing.T) {
	type account struct {
		Id string
	}

	server, sfAuth := setupTestServer("", http.StatusNoContent)
	defer server.Close()

	badReqServer, badReqSfAuth := setupTestServer("", http.StatusBadRequest)
	defer badReqServer.Close()

	type args struct {
		sf          *Salesforce
		sObjectName string
		record      any
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "successful_delete",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				record: account{
					Id: "1234",
				},
			},
			wantErr: false,
		},
		{
			name: "bad_request",
			args: args{
				sf:          buildSalesforceStruct(&badReqSfAuth),
				sObjectName: "Account",
				record: account{
					Id: "1234",
				},
			},
			wantErr: true,
		},
		{
			name: "bad_data",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				record:      "1",
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := doDeleteOne(tt.args.sf, tt.args.sObjectName, tt.args.record); (err != nil) != tt.wantErr {
				t.Errorf("doDeleteOne() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_doInsertCollection(t *testing.T) {
	type account struct {
		Name string
	}

	successfulResults := SalesforceResults{
		Results: []SalesforceResult{{
			Id:      "1234",
			Errors:  []SalesforceErrorMessage{},
			Success: true,
		}},
		HasSalesforceErrors: false,
	}

	server, sfAuth := setupTestServer(successfulResults.Results, http.StatusOK)
	defer server.Close()

	type args struct {
		sf          *Salesforce
		sObjectName string
		records     any
		batchSize   int
	}
	tests := []struct {
		name    string
		args    args
		want    SalesforceResults
		wantErr bool
	}{
		{
			name: "successful_insert_collection",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				records: []account{
					{
						Name: "test account 1",
					},
					{
						Name: "test account 2",
					},
				},
				batchSize: 200,
			},
			want:    successfulResults,
			wantErr: false,
		},
		{
			name: "bad_data",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				records:     "1",
				batchSize:   200,
			},
			want:    SalesforceResults{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := doInsertCollection(
				tt.args.sf,
				tt.args.sObjectName,
				tt.args.records,
				tt.args.batchSize,
			)
			if (err != nil) != tt.wantErr {
				t.Errorf("doInsertCollection() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("doInsertCollection() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_doUpdateCollection(t *testing.T) {
	type account struct {
		Id   string
		Name string
	}

	successfulResults := SalesforceResults{
		Results: []SalesforceResult{{
			Id:      "1234",
			Errors:  []SalesforceErrorMessage{},
			Success: true,
		}},
		HasSalesforceErrors: false,
	}

	server, sfAuth := setupTestServer(successfulResults.Results, http.StatusOK)
	defer server.Close()

	type args struct {
		sf          *Salesforce
		sObjectName string
		records     any
		batchSize   int
	}
	tests := []struct {
		name    string
		args    args
		want    SalesforceResults
		wantErr bool
	}{
		{
			name: "successful_update_collection",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				records: []account{
					{
						Id:   "1234",
						Name: "test account 1",
					},
					{
						Id:   "5678",
						Name: "test account 2",
					},
				},
				batchSize: 200,
			},
			want:    successfulResults,
			wantErr: false,
		},
		{
			name: "bad_data",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				records:     "1",
				batchSize:   200,
			},
			want:    SalesforceResults{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := doUpdateCollection(
				tt.args.sf,
				tt.args.sObjectName,
				tt.args.records,
				tt.args.batchSize,
			)
			if (err != nil) != tt.wantErr {
				t.Errorf("doUpdateCollection() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("doUpdateCollection() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_doUpsertCollection(t *testing.T) {
	type account struct {
		ExternalId__c string
		Name          string
	}

	successfulResults := SalesforceResults{
		Results: []SalesforceResult{{
			Id:      "1234",
			Errors:  []SalesforceErrorMessage{},
			Success: true,
		}},
		HasSalesforceErrors: false,
	}

	server, sfAuth := setupTestServer(successfulResults.Results, http.StatusOK)
	defer server.Close()

	type args struct {
		sf          *Salesforce
		sObjectName string
		fieldName   string
		records     any
		batchSize   int
	}
	tests := []struct {
		name    string
		args    args
		want    SalesforceResults
		wantErr bool
	}{
		{
			name: "successful_upsert_collection",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				fieldName:   "ExternalId__c",
				records: []account{
					{
						ExternalId__c: "1234",
						Name:          "test account 1",
					},
					{
						ExternalId__c: "5678",
						Name:          "test account 2",
					},
				},
				batchSize: 200,
			},
			want:    successfulResults,
			wantErr: false,
		},
		{
			name: "bad_data",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				fieldName:   "ExternalId__c",
				records:     "1",
				batchSize:   200,
			},
			want:    SalesforceResults{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := doUpsertCollection(
				tt.args.sf,
				tt.args.sObjectName,
				tt.args.fieldName,
				tt.args.records,
				tt.args.batchSize,
			)
			if (err != nil) != tt.wantErr {
				t.Errorf("doUpsertCollection() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("doUpsertCollection() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_doDeleteCollection(t *testing.T) {
	type account struct {
		Id string
	}

	successfulResults := SalesforceResults{
		Results: []SalesforceResult{{
			Id:      "1234",
			Errors:  []SalesforceErrorMessage{},
			Success: true,
		}},
		HasSalesforceErrors: false,
	}

	successfulResultsMultiBatch := SalesforceResults{
		Results: []SalesforceResult{
			{
				Id:      "1234",
				Errors:  []SalesforceErrorMessage{},
				Success: true,
			},
			{
				Id:      "1234",
				Errors:  []SalesforceErrorMessage{},
				Success: true,
			},
		},
		HasSalesforceErrors: false,
	}

	failedResults := SalesforceResults{
		Results: []SalesforceResult{{
			Id: "1234",
			Errors: []SalesforceErrorMessage{{
				Message:    "error",
				StatusCode: "500",
				Fields:     []string{},
			}},
			Success: false,
		}},
		HasSalesforceErrors: true,
	}

	server, sfAuth := setupTestServer(successfulResults.Results, http.StatusOK)
	defer server.Close()

	badReqServer, badReqSfAuth := setupTestServer("", http.StatusBadRequest)
	defer badReqServer.Close()

	sfErrorServer, sfErrorSfAuth := setupTestServer(failedResults.Results, http.StatusOK)
	defer sfErrorServer.Close()

	type args struct {
		sf          *Salesforce
		sObjectName string
		records     any
		batchSize   int
	}
	tests := []struct {
		name    string
		args    args
		want    SalesforceResults
		wantErr bool
	}{
		{
			name: "successful_delete_collection_single_batch",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				records: []account{
					{
						Id: "1234",
					},
					{
						Id: "5678",
					},
				},
				batchSize: 200,
			},
			want:    successfulResults,
			wantErr: false,
		},
		{
			name: "successful_delete_collection_multi_batch",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				records: []account{
					{
						Id: "1234",
					},
					{
						Id: "5678",
					},
				},
				batchSize: 1,
			},
			want:    successfulResultsMultiBatch,
			wantErr: false,
		},
		{
			name: "bad_data",
			args: args{
				sf:          buildSalesforceStruct(&sfAuth),
				sObjectName: "Account",
				records:     "1",
				batchSize:   200,
			},
			want:    SalesforceResults{},
			wantErr: true,
		},
		{
			name: "bad_request",
			args: args{
				sf:          buildSalesforceStruct(&badReqSfAuth),
				sObjectName: "Account",
				records: []account{
					{
						Id: "1234",
					},
				},
				batchSize: 1,
			},
			want:    SalesforceResults{Results: []SalesforceResult{}},
			wantErr: true,
		},
		{
			name: "salesforce_errors",
			args: args{
				sf:          buildSalesforceStruct(&sfErrorSfAuth),
				sObjectName: "Account",
				records: []account{
					{
						Id: "1234",
					},
				},
				batchSize: 1,
			},
			want:    failedResults,
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := doDeleteCollection(
				tt.args.sf,
				tt.args.sObjectName,
				tt.args.records,
				tt.args.batchSize,
			)
			if (err != nil) != tt.wantErr {
				t.Errorf("doDeleteCollection() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("doDeleteCollection() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_mapstructureDecode_StringToTime(t *testing.T) {
	type TestStruct struct {
		TimeField  time.Time  `salesforce:"timeField"`
		PtrField   *time.Time `salesforce:"ptrField"`
		EmptyTime  time.Time  `salesforce:"emptyTime"`
		EmptyPtr   *time.Time `salesforce:"emptyPtr"`
		OtherField string     `salesforce:"otherField"`
	}

	input := map[string]any{
		"timeField":  "2023-10-25T12:00:00.000+0000",
		"ptrField":   "2023-10-25T12:00:00.000+0000",
		"emptyTime":  "",
		"emptyPtr":   "",
		"otherField": "test",
	}

	var output TestStruct
	err := mapstructureDecode(input, &output, "salesforce")
	if err != nil {
		t.Fatalf("mapstructureDecode failed: %v", err)
	}

	expectedTime, _ := time.Parse("2006-01-02T15:04:05.000-0700", "2023-10-25T12:00:00.000+0000")

	if !output.TimeField.Equal(expectedTime) {
		t.Errorf("expected TimeField %v, got %v", expectedTime, output.TimeField)
	}

	if output.PtrField == nil || !output.PtrField.Equal(expectedTime) {
		t.Errorf("expected PtrField %v, got %v", expectedTime, output.PtrField)
	}

	if !output.EmptyTime.IsZero() {
		t.Errorf("expected EmptyTime to be zero time, got %v", output.EmptyTime)
	}

	if output.EmptyPtr != nil {
		t.Errorf("expected EmptyPtr to be nil, got %v", output.EmptyPtr)
	}

	if output.OtherField != "test" {
		t.Errorf("expected OtherField 'test', got '%s'", output.OtherField)
	}
}

func Test_convertToString(t *testing.T) {
	strVal := "test"
	intVal := 123
	int64Val := int64(123)
	floatVal := 123.45

	tests := []struct {
		name      string
		value     any
		wantStr   string
		wantValid bool
	}{
		{"string", "test", "test", true},
		{"int", 123, "123", true},
		{"int64", int64(123), "123", true},
		{"float64", 123.45, "123.45", true},
		{"zero int", 0, "", false},
		{"zero int64", int64(0), "", false},
		{"zero float64", float64(0), "", false},
		{"pointer to string", &strVal, "test", true},
		{"pointer to int", &intVal, "123", true},
		{"pointer to int64", &int64Val, "123", true},
		{"pointer to float64", &floatVal, "123.45", true},
		{"nil", nil, "", false},
		{"nil pointer", (*string)(nil), "", false},
		{"unsupported type", []string{}, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotStr, gotValid := convertToString(tt.value)
			if gotStr != tt.wantStr {
				t.Errorf("convertToString() gotStr = %v, want %v", gotStr, tt.wantStr)
			}
			if gotValid != tt.wantValid {
				t.Errorf("convertToString() gotValid = %v, want %v", gotValid, tt.wantValid)
			}
		})
	}
}

func Test_mapstructureDecode_CustomTag(t *testing.T) {
	t.Run("json_tag", func(t *testing.T) {
		type TestStruct struct {
			Field1 string `json:"field1"`
			Field2 int    `json:"field2"`
		}

		input := map[string]any{
			"field1": "test value",
			"field2": 42,
		}

		var output TestStruct
		err := mapstructureDecode(input, &output, "json")
		if err != nil {
			t.Errorf("mapstructureDecode() error = %v", err)
			return
		}

		if output.Field1 != "test value" {
			t.Errorf("Field1 = %v, want 'test value'", output.Field1)
		}
		if output.Field2 != 42 {
			t.Errorf("Field2 = %v, want 42", output.Field2)
		}
	})

	t.Run("csv_tag", func(t *testing.T) {
		type TestStruct struct {
			Field1 string `csv:"csvField1"`
			Field2 int    `csv:"csvField2"`
		}

		input := map[string]any{
			"csvField1": "csv test",
			"csvField2": 100,
		}

		var output TestStruct
		err := mapstructureDecode(input, &output, "csv")
		if err != nil {
			t.Errorf("mapstructureDecode() error = %v", err)
			return
		}

		if output.Field1 != "csv test" {
			t.Errorf("Field1 = %v, want 'csv test'", output.Field1)
		}
		if output.Field2 != 100 {
			t.Errorf("Field2 = %v, want 100", output.Field2)
		}
	})

	t.Run("salesforce_tag", func(t *testing.T) {
		type TestStruct struct {
			Field1 string `salesforce:"Name"`
			Field2 int    `salesforce:"Active"`
		}

		input := map[string]any{
			"Name":   "Account Name",
			"Active": 1,
		}

		var output TestStruct
		err := mapstructureDecode(input, &output, "salesforce")
		if err != nil {
			t.Errorf("mapstructureDecode() error = %v", err)
			return
		}

		if output.Field1 != "Account Name" {
			t.Errorf("Field1 = %v, want 'Account Name'", output.Field1)
		}
		if output.Field2 != 1 {
			t.Errorf("Field2 = %v, want 1", output.Field2)
		}
	})

	t.Run("mapstructure_tag_backward_compatibility", func(t *testing.T) {
		type TestStruct struct {
			Field1 string `mapstructure:"mapField1"`
			Field2 int    `mapstructure:"mapField2"`
		}

		input := map[string]any{
			"mapField1": "mapstructure value",
			"mapField2": 999,
		}

		var output TestStruct
		err := mapstructureDecode(input, &output, "salesforce")
		if err != nil {
			t.Errorf("mapstructureDecode() error = %v", err)
			return
		}

		if output.Field1 != "mapstructure value" {
			t.Errorf("Field1 = %v, want 'mapstructure value'", output.Field1)
		}
		if output.Field2 != 999 {
			t.Errorf("Field2 = %v, want 999", output.Field2)
		}
	})

	t.Run("mixed_tags_salesforce_and_mapstructure", func(t *testing.T) {
		type TestStruct struct {
			Field1 string `salesforce:"sfField"`
			Field2 int    `                     mapstructure:"mapField"`
		}

		input := map[string]any{
			"sfField":  "salesforce field",
			"mapField": 123,
		}

		var output TestStruct
		err := mapstructureDecode(input, &output, "salesforce")
		if err != nil {
			t.Errorf("mapstructureDecode() error = %v", err)
			return
		}

		if output.Field1 != "salesforce field" {
			t.Errorf("Field1 = %v, want 'salesforce field'", output.Field1)
		}
		if output.Field2 != 123 {
			t.Errorf("Field2 = %v, want 123", output.Field2)
		}
	})

	t.Run("custom_tag_with_mapstructure_fallback", func(t *testing.T) {
		type TestStruct struct {
			Field1 string `json:"jsonField"`
			Field2 int    `                 mapstructure:"mapField"`
		}

		input := map[string]any{
			"jsonField": "json value",
			"mapField":  456,
		}

		var output TestStruct
		err := mapstructureDecode(input, &output, "json")
		if err != nil {
			t.Errorf("mapstructureDecode() error = %v", err)
			return
		}

		if output.Field1 != "json value" {
			t.Errorf("Field1 = %v, want 'json value'", output.Field1)
		}
		if output.Field2 != 456 {
			t.Errorf("Field2 = %v, want 456", output.Field2)
		}
	})
}

func Test_doUpsertOne_escapesPathSegments(t *testing.T) {
	type account struct {
		ExternalId__c string
		Name          string
	}

	tests := []struct {
		name       string
		externalId string
		wantSuffix string
	}{
		{name: "slash", externalId: "a/b", wantSuffix: "/sobjects/Account/ExternalId__c/a%2Fb"},
		{
			name:       "question_mark",
			externalId: "a?b=c",
			wantSuffix: "/sobjects/Account/ExternalId__c/a%3Fb=c",
		},
		{name: "hash", externalId: "a#b", wantSuffix: "/sobjects/Account/ExternalId__c/a%23b"},
		{
			name:       "percent",
			externalId: "50%off",
			wantSuffix: "/sobjects/Account/ExternalId__c/50%25off",
		},
		{name: "space", externalId: "a b", wantSuffix: "/sobjects/Account/ExternalId__c/a%20b"},
		{name: "plain", externalId: "1234", wantSuffix: "/sobjects/Account/ExternalId__c/1234"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, sfAuth, captured := setupTestServerWithCapture(
				SalesforceResult{Id: "1234", Errors: []SalesforceErrorMessage{}, Success: true},
				http.StatusOK,
			)
			defer server.Close()

			_, err := doUpsertOne(
				buildSalesforceStruct(&sfAuth),
				"Account",
				"ExternalId__c",
				account{ExternalId__c: tt.externalId, Name: "test account"},
			)
			if err != nil {
				t.Fatalf("doUpsertOne() error = %v", err)
			}
			req := *captured
			if req == nil {
				t.Fatal("no request reached the server")
			}
			if !strings.HasSuffix(req.RequestURI, tt.wantSuffix) {
				t.Errorf("request URI = %q, want suffix %q", req.RequestURI, tt.wantSuffix)
			}
			if req.URL.RawQuery != "" {
				t.Errorf(
					"unexpected query string %q in request URI %q",
					req.URL.RawQuery,
					req.RequestURI,
				)
			}
		})
	}
}

func Test_doUpdateOne_and_doDeleteOne_escapeRecordId(t *testing.T) {
	type account struct {
		Id   string
		Name string
	}
	record := account{Id: "001/abc?x=1", Name: "test account"}
	wantSuffix := "/sobjects/Account/001%2Fabc%3Fx=1"

	t.Run("update", func(t *testing.T) {
		server, sfAuth, captured := setupTestServerWithCapture("", http.StatusNoContent)
		defer server.Close()
		if err := doUpdateOne(buildSalesforceStruct(&sfAuth), "Account", record); err != nil {
			t.Fatalf("doUpdateOne() error = %v", err)
		}
		if req := *captured; req == nil || !strings.HasSuffix(req.RequestURI, wantSuffix) {
			t.Errorf("request = %+v, want URI suffix %q", req, wantSuffix)
		}
	})

	t.Run("delete", func(t *testing.T) {
		server, sfAuth, captured := setupTestServerWithCapture("", http.StatusNoContent)
		defer server.Close()
		if err := doDeleteOne(buildSalesforceStruct(&sfAuth), "Account", record); err != nil {
			t.Fatalf("doDeleteOne() error = %v", err)
		}
		if req := *captured; req == nil || !strings.HasSuffix(req.RequestURI, wantSuffix) {
			t.Errorf("request = %+v, want URI suffix %q", req, wantSuffix)
		}
	})
}

func Test_doUpsertCollection_escapesPathSegments(t *testing.T) {
	type account struct {
		ExternalId__c string
	}
	server, sfAuth, captured := setupTestServerWithCapture(
		[]SalesforceResult{{Id: "1234", Errors: []SalesforceErrorMessage{}, Success: true}},
		http.StatusOK,
	)
	defer server.Close()

	_, err := doUpsertCollection(
		buildSalesforceStruct(&sfAuth),
		"Account",
		"ExternalId__c",
		[]account{{ExternalId__c: "1"}},
		200,
	)
	if err != nil {
		t.Fatalf("doUpsertCollection() error = %v", err)
	}
	// plain names must be sent unchanged
	if req := *captured; req == nil ||
		!strings.HasSuffix(req.RequestURI, "/composite/sobjects/Account/ExternalId__c") {
		t.Errorf(
			"request = %+v, want URI suffix %q",
			req,
			"/composite/sobjects/Account/ExternalId__c",
		)
	}

	// names containing reserved characters must stay inside their path segment
	_, err = doUpsertCollection(
		buildSalesforceStruct(&sfAuth),
		"My/Object__c",
		"Ext?Id__c",
		[]map[string]any{{"Ext?Id__c": "1"}},
		200,
	)
	if err != nil {
		t.Fatalf("doUpsertCollection() error = %v", err)
	}
	wantSuffix := "/composite/sobjects/My%2FObject__c/Ext%3FId__c"
	if req := *captured; req == nil || !strings.HasSuffix(req.RequestURI, wantSuffix) {
		t.Errorf("request = %+v, want URI suffix %q", req, wantSuffix)
	}
}

func Test_doDeleteCollection_escapesIds(t *testing.T) {
	type account struct {
		Id string
	}
	server, sfAuth, captured := setupTestServerWithCapture(
		[]SalesforceResult{{Id: "1234", Errors: []SalesforceErrorMessage{}, Success: true}},
		http.StatusOK,
	)
	defer server.Close()

	_, err := doDeleteCollection(
		buildSalesforceStruct(&sfAuth),
		"Account",
		[]account{{Id: "001&allOrNone=true"}, {Id: "002"}},
		200,
	)
	if err != nil {
		t.Fatalf("doDeleteCollection() error = %v", err)
	}
	req := *captured
	if req == nil {
		t.Fatal("no request reached the server")
	}
	if got, want := req.URL.Query().Get("ids"), "001&allOrNone=true,002"; got != want {
		t.Errorf("ids = %q, want %q (request URI %q)", got, want, req.RequestURI)
	}
	if got := req.URL.Query().Get("allOrNone"); got != "false" {
		t.Errorf("allOrNone = %q, want %q (request URI %q)", got, "false", req.RequestURI)
	}
}
