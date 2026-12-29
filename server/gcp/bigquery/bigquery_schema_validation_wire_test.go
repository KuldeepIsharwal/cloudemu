package bigquery_test

import (
	"net/http"
	"testing"
)

// TestWireTableSchemaValidation pins the schema edits BigQuery refuses on
// tables.patch / tables.update (and on create), and the ones it allows.
func TestWireTableSchemaValidation(t *testing.T) {
	t.Parallel()

	srv := wireServer(t)

	code, _ := do(t, http.MethodPost, srv.URL+"/bigquery/v2/projects/"+wireProject+"/datasets",
		`{"datasetReference":{"projectId":"`+wireProject+`","datasetId":"ds1"}}`)
	if code != http.StatusOK {
		t.Fatalf("create dataset = %d", code)
	}

	base := `{"name":"id","type":"STRING","mode":"REQUIRED"},{"name":"name","type":"STRING","mode":"NULLABLE"}`
	tables := srv.URL + "/bigquery/v2/projects/" + wireProject + "/datasets/ds1/tables"
	body := func(fields string) string {
		return `{"tableReference":{"projectId":"` + wireProject + `","datasetId":"ds1","tableId":"t1"},"schema":{"fields":[` + fields + `]}}`
	}

	code, _ = do(t, http.MethodPost, tables, body(base))
	if code != http.StatusOK {
		t.Fatalf("create table = %d", code)
	}

	refused := []struct {
		name   string
		method string
		fields string
	}{
		{"patch adds a required column", http.MethodPatch, base + `,{"name":"extra","type":"STRING","mode":"REQUIRED"}`},
		{"update adds a required column", http.MethodPut, base + `,{"name":"extra","type":"STRING","mode":"REQUIRED"}`},
		{"patch changes a column type", http.MethodPatch, `{"name":"id","type":"INT64","mode":"REQUIRED"},{"name":"name","type":"STRING","mode":"NULLABLE"}`},
		{"patch names an unknown type", http.MethodPatch, base + `,{"name":"extra","type":"FROBNICATE","mode":"NULLABLE"}`},
		{"update names an unknown type", http.MethodPut, base + `,{"name":"extra","type":"FROBNICATE","mode":"NULLABLE"}`},
	}

	for _, tc := range refused {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			code, resp := do(t, tc.method, tables+"/t1", body(tc.fields))
			if code != http.StatusBadRequest {
				t.Fatalf("%s = %d, want 400: %v", tc.name, code, resp)
			}

			errObj, _ := resp["error"].(map[string]any)
			errs, _ := errObj["errors"].([]any)
			if len(errs) == 0 {
				t.Fatalf("%s: no error.errors in %v", tc.name, resp)
			}

			first, _ := errs[0].(map[string]any)
			if first["reason"] != "invalid" {
				t.Errorf("%s: reason = %v, want invalid", tc.name, first["reason"])
			}
		})
	}

	allowed := base + `,{"name":"extra","type":"STRING","mode":"NULLABLE"}`

	code, _ = do(t, http.MethodPatch, tables+"/t1", body(allowed))
	if code != http.StatusOK {
		t.Fatalf("patch adding a nullable column = %d, want 200", code)
	}

	relaxed := `{"name":"id","type":"STRING","mode":"NULLABLE"},{"name":"name","type":"STRING","mode":"NULLABLE"},{"name":"extra","type":"STRING","mode":"NULLABLE"}`

	code, _ = do(t, http.MethodPatch, tables+"/t1", body(relaxed))
	if code != http.StatusOK {
		t.Fatalf("patch relaxing REQUIRED to NULLABLE = %d, want 200", code)
	}

	bad := `{"tableReference":{"projectId":"` + wireProject + `","datasetId":"ds1","tableId":"bad"},"schema":{"fields":[{"name":"x","type":"FROBNICATE","mode":"NULLABLE"}]}}`

	code, _ = do(t, http.MethodPost, tables, bad)
	if code != http.StatusBadRequest {
		t.Fatalf("create with an unknown field type = %d, want 400", code)
	}
}
