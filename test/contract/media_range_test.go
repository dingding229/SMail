package contract

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"strings"
	"testing"

	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	validationerrors "github.com/pb33f/libopenapi-validator/errors"
	"go.yaml.in/yaml/v4"
)

// 克隆原始契约，将匹配的媒体范围扩展为等价精确类型；其余所有响应与 schema 原封不动。
// 精确类型优先于 type/*，type/* 优先于 */*，且保留响应状态及所有声明的头部。
func mediaRangeMatches(pattern, actual string) bool {
	p, required, err := mime.ParseMediaType(pattern)
	if err != nil {
		return false
	}
	a, got, err := mime.ParseMediaType(actual)
	if err != nil {
		return false
	}
	pp := strings.Split(strings.ToLower(p), "/")
	aa := strings.Split(strings.ToLower(a), "/")
	if len(pp) != 2 || len(aa) != 2 || aa[0] == "*" || aa[1] == "*" || !(pp[0] == "*" && pp[1] == "*" || pp[0] == aa[0] && pp[1] == "*") {
		return false
	}
	for key, value := range required {
		actualValue, exists := got[key]
		if !exists || (key == "charset" && !strings.EqualFold(actualValue, value)) || (key != "charset" && actualValue != value) {
			return false
		}
	}
	return true
}
func expandRanges(node any, actual string) bool {
	changed := false
	switch value := node.(type) {
	case map[string]any:
		if content, ok := value["content"].(map[string]any); ok {
			actualType, actualParams, err := mime.ParseMediaType(actual)
			if err == nil {
				exact := false
				var selected any
				best := -1
				for pattern, def := range content {
					p, params, err := mime.ParseMediaType(pattern)
					if err != nil {
						continue
					}
					if strings.EqualFold(p, actualType) {
						matched := true
						for k, v := range params {
							av, ok := actualParams[k]
							if !ok || (k == "charset" && !strings.EqualFold(av, v)) || (k != "charset" && av != v) {
								matched = false
								break
							}
						}
						if matched {
							exact = true
							break
						}
					}
					if !mediaRangeMatches(pattern, actual) {
						continue
					}
					score := len(params)
					if !strings.HasPrefix(p, "*/") {
						score += 1000
					}
					if score > best {
						best = score
						selected = def
					}
				}
				if !exact && best >= 0 {
					content[strings.ToLower(actualType)] = selected
					changed = true
				}
			}
		}
		for _, v := range value {
			if expandRanges(v, actual) {
				changed = true
			}
		}
	case []any:
		for _, v := range value {
			if expandRanges(v, actual) {
				changed = true
			}
		}
	}
	return changed
}

var mediaValidators = map[string]validator.Validator{}

func validateResponse(req *http.Request, resp *http.Response, body []byte) (bool, []*validationerrors.ValidationError, error) {
	first := *resp
	first.Body = io.NopCloser(bytes.NewReader(body))
	ok, issues := validate.ValidateHttpResponse(req, &first)
	if ok {
		return ok, issues, nil
	}
	actual, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return ok, issues, nil
	}
	actual = mime.FormatMediaType(strings.ToLower(actual), params)
	adapted, exists := mediaValidators[actual]
	if !exists {
		var doc map[string]any
		if err = yaml.Unmarshal(specDocument, &doc); err != nil {
			return false, nil, err
		}
		if !expandRanges(doc, actual) {
			return ok, issues, nil
		}
		serialized, err := yaml.Marshal(doc)
		if err != nil {
			return false, nil, err
		}
		openapi, err := libopenapi.NewDocument(serialized)
		if err != nil {
			return false, nil, err
		}
		v, errs := validator.NewValidator(openapi)
		if len(errs) > 0 {
			return false, nil, errs[0]
		}
		adapted = v
		mediaValidators[actual] = v
	}
	second := *resp
	second.Body = io.NopCloser(bytes.NewReader(body))
	ok, issues = adapted.ValidateHttpResponse(req, &second)
	return ok, issues, nil
}

func TestMediaRanges(t *testing.T) {
	for _, tc := range []struct {
		pattern, actual string
		want            bool
	}{
		{"*/*", "image/png", true}, {"image/*", "image/png; charset=binary", true}, {"image/*", "text/plain", false},
		{"application/*", "image/png", false}, {"*/png", "image/png", false}, {"image/png", "image/png", false},
		{"IMAGE/*; level=1", "image/png; level=1", true}, {"image/*; level=1", "image/png; level=2", false}, {"image/*; level=A", "image/png; level=a", false},
	} {
		if got := mediaRangeMatches(tc.pattern, tc.actual); got != tc.want {
			t.Errorf("媒体范围 %s 与 %s 的匹配错误", tc.pattern, tc.actual)
		}
	}
	content := map[string]any{"*/*": "global", "image/*": "image", "text/plain": "exact"}
	root := map[string]any{"content": content}
	if !expandRanges(root, "image/png") || content["image/png"] != "image" {
		t.Error("type/* 必须优先于 */*")
	}
	expandRanges(root, "text/plain")
	if content["text/plain"] != "exact" {
		t.Error("范围不得覆盖精确类型")
	}
}

func TestWildcardValidationDoesNotSkipSchemaOrStatus(t *testing.T) {
	originalSpec, originalValidator, originalCache := specDocument, validate, mediaValidators
	t.Cleanup(func() { specDocument, validate, mediaValidators = originalSpec, originalValidator, originalCache })
	specDocument = []byte(`openapi: 3.1.0
info: {title: 媒体范围测试, version: '1'}
servers: [{url: /api/v1}]
paths:
  /probe:
    get:
      responses:
        '200':
          description: OK
          content:
            application/*:
              schema:
                type: object
                required: [ok]
                properties:
                  ok: {type: boolean}
`)
	doc, err := libopenapi.NewDocument(specDocument)
	if err != nil {
		t.Fatal(err)
	}
	var errs []error
	validate, errs = validator.NewValidator(doc)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	mediaValidators = map[string]validator.Validator{}
	req, err := http.NewRequest("GET", "http://localhost/api/v1/probe", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name              string
		status            int
		contentType, body string
		valid             bool
	}{
		{"有效范围及正文", 200, "application/json", `{"ok":true}`, true},
		{"正文不符合 schema", 200, "application/json", `{"ok":"wrong"}`, false},
		{"未声明状态", 201, "application/json", `{"ok":true}`, false},
		{"不匹配的媒体类型", 200, "image/png", `{"ok":true}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": []string{tc.contentType}}, Request: req}
			ok, issues, err := validateResponse(req, response, []byte(tc.body))
			if err != nil || ok != tc.valid {
				t.Errorf("响应校验错误: ok=%t, err=%v, issues=%v", ok, err, issues)
			}
		})
	}
}
