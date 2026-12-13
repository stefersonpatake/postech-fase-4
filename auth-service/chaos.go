package main

import (
	"encoding/json"
	"log"
	"net/http"
	"sync/atomic"
)

// chaosMode liga uma falha proposital no /validate, usada só para demonstrar
// o alerta de 5xx e o self-healing da fase 4. O estado fica apenas na memória
// do processo: um "kubectl rollout restart" (o self-healing) desliga a falha.
var chaosMode atomic.Bool

type chaosRequest struct {
	Enabled bool `json:"enabled"`
}

// chaosHandler liga ou desliga o modo de falha. Protegido pela MASTER_KEY.
//
//	POST /admin/chaos {"enabled": true}  liga
//	POST /admin/chaos {"enabled": false} desliga
//	GET  /admin/chaos                    mostra o estado
func (a *App) chaosHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var req chaosRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Corpo inválido, use {\"enabled\": true|false}", http.StatusBadRequest)
			return
		}
		chaosMode.Store(req.Enabled)
		log.Printf("Modo de falha (chaos) alterado para %v", req.Enabled)
	default:
		http.Error(w, "Método não permitido", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"enabled": chaosMode.Load()})
}
