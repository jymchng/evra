package model

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// /models is read in the provider's order, with the prices and context
// windows a provider publishes (OpenRouter style: USD per token).
func TestListModelInfoPricing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"data":[
		  {"id":"z-model","context_length":200000,"pricing":{"prompt":"0.000003","completion":"0.000015","input_cache_read":"0.0000003"}},
		  {"id":"a-model"},
		  {"id":"router","pricing":{"prompt":"-1","completion":"-1"}}]}`)
	}))
	defer srv.Close()
	infos, err := ListModelInfo(context.Background(), ProviderConfig{Name: "gw", Wire: WireOpenAI, BaseURL: srv.URL + "/v1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 3 || infos[0].ID != "z-model" || infos[1].ID != "a-model" {
		t.Fatalf("order: %+v", infos)
	}
	p := infos[0].Pricing
	if p == nil || p.InputPerMTok < 2.99 || p.InputPerMTok > 3.01 || p.OutputPerMTok < 14.99 || p.CacheReadPerMTok < 0.29 || infos[0].ContextLength != 200000 {
		t.Fatalf("z-model = %+v %+v", infos[0], p)
	}
	if infos[1].Pricing != nil || infos[2].Pricing != nil {
		t.Fatal("price invented for a model without one")
	}
}
