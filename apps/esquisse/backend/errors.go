package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// errorCode classifies an error for the frontend.
func errorCode(err error) string {
	var apiErr *anthropic.Error
	var hErr *httpError
	var netErr net.Error
	switch {
	case errors.Is(err, errNoKey):
		return "nokey"
	case errors.Is(err, errBudget):
		return "budget"
	case errors.Is(err, errStoreFull), errors.Is(err, errDiskFull):
		return "storage"
	case errors.As(err, &apiErr), errors.As(err, &hErr):
		return "api"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &netErr), strings.Contains(err.Error(), "dial tcp"), strings.Contains(err.Error(), "no such host"):
		return "network"
	}
	return "other"
}

// friendlyError turns an error into a short French message for the screen.
func friendlyError(err error) string {
	var apiErr *anthropic.Error
	var hErr *httpError
	var netErr net.Error
	switch {
	case errors.Is(err, errNoKey):
		return "Clé absente (voir le README)."
	case errors.Is(err, errBudget):
		return "Budget du jour épuisé, retour à 0 h."
	case errors.Is(err, errStoreFull):
		return "Stockage plein : supprime des séances."
	case errors.Is(err, errDiskFull):
		return "Tablette presque pleine : rien n'est écrit."
	case errors.Is(err, errRefused):
		return "Le modèle a refusé ce dessin."
	case errors.Is(err, errEmpty):
		return "Pas de réponse du modèle. Réessaie."
	case errors.Is(err, context.DeadlineExceeded):
		return "Le modèle a mis trop de temps. Réessaie."
	case errors.As(err, &apiErr):
		switch apiErr.StatusCode {
		case 401, 403:
			return "Clé Anthropic refusée."
		case 429:
			return "Trop de requêtes ou crédit épuisé."
		}
		return fmt.Sprintf("Erreur API Claude (%d).", apiErr.StatusCode)
	case errors.As(err, &hErr):
		switch hErr.Status {
		case 401:
			return "Clé OpenRouter refusée."
		case 402, 403:
			return "Crédit OpenRouter épuisé."
		case 429:
			return "OpenRouter : trop de requêtes."
		}
		return fmt.Sprintf("Erreur OpenRouter (%d).", hErr.Status)
	case errors.As(err, &netErr), strings.Contains(err.Error(), "dial tcp"), strings.Contains(err.Error(), "no such host"):
		return "Pas de réseau : vérifie le Wi-Fi."
	}
	return "Erreur : " + err.Error()
}
