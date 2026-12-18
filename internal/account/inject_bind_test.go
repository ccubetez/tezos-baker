package account

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"baker/internal/octez"
)

// Независимый вектор Taquito (local-forging 25.0.0, signer и utils 25.2.0).
// Оба аккаунта и хеш блока синтетические. В сеть операция не отправляется.
const (
	injectManager   = "tz1SuVm2EtvzCVfkgpgDWNnvXFNJpL6z1kCC"
	injectManagerPK = "edpkvDxUGLDT2dsK6LJTST5SV2pZ5mBQYHRVNjMR8jSbwfWnjaytr7"
	injectLocalPK   = "edpkttRkAvTk3ojtZxejSHwyfbyfnoUzedZRi7b5ThWtH11k6pxtia"
	injectBranch    = "BKrgZvDbGwQrjraoyG2HvtxtpocF1TcZmjLiT2EW9fcKa5QqcBp"
	injectUnsigned  = "131313131313131313131313131313131313131313131313131313131313131372004fb5b6ecdb4c8e04a02acb3cdff3b4bc051a4485d00f8f0198750000204040e364c10f2bec9c1fe500a1cd4c247c89d650a01ed7e82caba867877c2100"
	injectSigned    = injectUnsigned + "01e5d9685c0c5a22e353ddc1b298c7d1f644007348a1ae03edd66bc3390693698407d9968f403bad894d4f24a25a4df8ea4c8aadf8395e67c6b2aedb23fb880b"
	injectEdSig     = "edsigtY4ASCKo3gorXQKw9fQ8hPsenexqB4ef8rAUHojrXnZ8x7xmXVxccd1gCYicRdyLqsb9xodvqpJPRp5EHhV8WKPvPFJTAg"
	injectSig       = "sigNEhK96tmkcpUDLe1dYwk6b91psuCRn4mAQjZTjsXSYBeJ2B2c3XXZmm9x6pLAnzQL7Y3Hra1CLch232dZ9AKGKpYTcp2z"
	injectHash      = "opY2xJNGtbjYFoWmpxp1cZmTaP67axK2AqupyM9cSS1URqhyj5A"
)

func injectVector() (LocalKey, BindPlan) {
	key := LocalKey{State: "ready", Address: "tz1WiJe7XafhRwDHgcoYjNVrFvXZGXBNihfY", PublicKey: injectLocalPK}
	plan := BindPlan{Branch: injectBranch, ManagerPK: injectManagerPK, Level: 300, Counter: "143", Fee: "2000", Gas: "15000", Payload: "03" + injectUnsigned}
	return key, plan
}

func TestInjectBindRejectsInvalidSignatureAndPlan(t *testing.T) {
	key, p := injectVector()
	port := loopback(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("некорректные данные попали в RPC %s", r.URL.Path)
		http.Error(w, "unexpected", 400)
	})
	for name, signature := range map[string]string{
		"empty":           "",
		"checksum":        injectEdSig[:len(injectEdSig)-1] + "1",
		"leading_zero":    "1" + injectSig,
		"oversized":       strings.Repeat("a", 4096),
		"wrong_watermark": "edsigtZZ8eC7uJG7oJBZus6gHNcH1vMXUmij71EbCy1yPbbiij3NPYwQpoQAEGgfryo53b98UdXMmsFXSkpvDJzZu4MKwaGw7Mm",
		"wrong_account":   "edsigtghTCvFuPYpqECqaPp66PYBWAY6D87FyS7W42WA17qSnn49pRZ5kaB25X21toA7aPYmT7WuwP8S1bhd5FYvPCsq7eNigyG",
		"wrong_prefix":    "spsig164NeCi9F6axrPLPyn76Q1GWvefUGVQmEjY4LFuBLLTu5MfzDB7uUhFcrKfuPZrrV3rgnFiCSLVLnJk99RpfEUrw3zwYCN",
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := InjectBind(t.Context(), port, injectManager, key, p, signature, func() bool { return true }); err == nil || got != "" {
				t.Fatal("принята недействительная подпись")
			}
		})
	}
	for name, change := range map[string]func(*LocalKey, *BindPlan){
		"new_local_key": func(k *LocalKey, p *BindPlan) { k.Address, k.PublicKey = futurePKH, futurePK },
		"fee":           func(k *LocalKey, p *BindPlan) { p.Fee = "2001" },
		"manager_key":   func(k *LocalKey, p *BindPlan) { p.ManagerPK = injectLocalPK },
		"payload":       func(k *LocalKey, p *BindPlan) { p.Payload += "00" },
		"unsigned":      func(k *LocalKey, p *BindPlan) { p.Payload = injectUnsigned },
	} {
		t.Run(name, func(t *testing.T) {
			local, plan := key, p
			change(&local, &plan)
			if got, err := InjectBind(t.Context(), port, injectManager, local, plan, injectEdSig, func() bool { return true }); err == nil || got != "" {
				t.Fatal("принята подмена параметров")
			}
		})
	}
}

func TestInjectBindRPC(t *testing.T) {
	const (
		block     = "/chains/main/blocks/" + injectBranch
		manager   = block + "/context/contracts/" + injectManager
		preapply  = "/chains/main/blocks/head/helpers/preapply/operations"
		injection = "/injection/operation?chain=main"
	)
	for _, tc := range []struct {
		name                          string
		preapplyCount, injectionCount int32
		success                       bool
	}{
		{"edsig", 1, 1, true},
		{"sig", 1, 1, true},
		{"wrong_network", 0, 0, false},
		{"stale_counter", 0, 0, false},
		{"revoked", 1, 0, false},
		{"preapply_refused", 1, 0, false},
		{"extra_operation", 1, 0, false},
		{"changed_fee", 1, 0, false},
		{"changed_key", 1, 0, false},
		{"failed_status", 1, 0, false},
		{"unconfirmed", 1, 1, false},
		{"redirect", 1, 1, false},
		{"other_hash", 1, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key, p := injectVector()
			sig := injectEdSig
			if tc.name == "sig" {
				sig = injectSig
			}
			var checks, sends atomic.Int32
			read := map[string]any{
				"/chains/main/chain_id":            octez.ChainID,
				"/chains/main/blocks/genesis/hash": octez.Genesis,
				walletHead:                         map[string]any{"chain_id": octez.ChainID, "hash": injectBranch, "level": p.Level, "protocol": BindProtocol},
				block + "/protocols":               map[string]string{"protocol": BindProtocol, "next_protocol": BindProtocol},
				manager + "/manager_key":           injectManagerPK,
				manager + "/counter":               "142",
			}
			switch tc.name {
			case "stale_counter":
				read[manager+"/counter"] = "143"
			case "wrong_network":
				read["/chains/main/chain_id"] = "NetXdQprcVkpaWU"
			}
			port := loopback(t, func(w http.ResponseWriter, r *http.Request) {
				path := r.URL.RequestURI()
				if value, ok := read[path]; ok && r.Method == http.MethodGet {
					json.NewEncoder(w).Encode(value)
					return
				}
				if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
					t.Error("неверный запрос", r.Method, path)
					http.NotFound(w, r)
					return
				}
				switch path {
				case preapply:
					checks.Add(1)
					content := map[string]any{"kind": "update_consensus_key", "source": injectManager, "pk": injectLocalPK, "counter": "143", "fee": "2000", "gas_limit": "15000", "storage_limit": "0"}
					var request []map[string]any
					if json.NewDecoder(r.Body).Decode(&request) != nil || len(request) != 1 || len(request[0]) != 4 ||
						request[0]["protocol"] != BindProtocol || request[0]["branch"] != injectBranch ||
						(request[0]["signature"] != injectEdSig && request[0]["signature"] != injectSig) ||
						!reflect.DeepEqual(request[0]["contents"], []any{content}) {
						t.Error("неверный preapply")
						http.Error(w, "bad request", 400)
						return
					}
					if tc.name == "preapply_refused" {
						http.Error(w, sig, 500)
						return
					}
					status := "applied"
					if tc.name == "failed_status" {
						status = "failed"
					}
					content["metadata"] = map[string]any{
						"operation_result": map[string]string{"status": status},
						"balance_updates": []map[string]string{
							{"kind": "contract", "contract": injectManager, "change": "-2000"},
							{"kind": "accumulator", "category": "block fees", "change": "2000"},
						},
					}
					result := []any{content}
					switch tc.name {
					case "extra_operation":
						result = append(result, content)
					case "changed_fee":
						content["fee"] = "2001"
					case "changed_key":
						content["pk"] = futurePK
					}
					json.NewEncoder(w).Encode([]map[string]any{{"contents": result, "signature": injectSig}})
				case injection:
					sends.Add(1)
					raw, err := io.ReadAll(r.Body)
					if checks.Load() != 1 || err != nil || string(raw) != strconv.Quote(injectSigned) {
						t.Error("порядок запросов или подписанные байты не совпадают с Taquito")
					}
					switch tc.name {
					case "unconfirmed":
						http.Error(w, injectSigned, 503)
					case "redirect":
						http.Redirect(w, r, "/other", 307)
					case "other_hash":
						json.NewEncoder(w).Encode("oneDGhZacw99EEFaYDTtWfz5QEhUW3PPVFsHa7GShnLPuDn7gSd")
					default:
						json.NewEncoder(w).Encode(injectHash)
					}
				default:
					t.Error("неожиданный вызов", path)
					http.NotFound(w, r)
				}
			})
			allowed := func() bool { return tc.name != "revoked" || checks.Load() == 0 }
			got, err := InjectBind(t.Context(), port, injectManager, key, p, sig, allowed)
			expected := ""
			if tc.injectionCount > 0 {
				expected = injectHash
			}
			if got != expected || (err == nil) != tc.success || checks.Load() != tc.preapplyCount || sends.Load() != tc.injectionCount {
				t.Fatalf("preapply=%d, injection=%d, хеш=%q, ошибка=%v", checks.Load(), sends.Load(), got, err)
			}
			if err != nil && (strings.Contains(err.Error(), sig) || strings.Contains(err.Error(), injectSigned)) {
				t.Error("в ошибке есть подпись или подписанные байты")
			}
		})
	}
}
