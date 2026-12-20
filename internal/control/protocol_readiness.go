package control

import (
	"slices"

	"baker/internal/install"
)

// Версии Octez и протокола нумеруются независимо. Для каждого перехода
// сверяем полные хеши и конкретные выпуски, включая возможную замену кандидата.
// Источники для 025 → 026 (исторический переход через UAU):
// https://octez.tezos.com/docs/CHANGES.html#version-26-1
// https://forum.tezosagora.org/t/7273
const (
	protocolUshuaia  = "PsUshuai9QapM5TGj1JpuVGkdxz5GykdnEvS6Rh8SUVrARvZLCY"
	protocolUshuaia2 = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"
)

// Оцениваем только совместимость версии Octez. Разрешение на установку
// и готовность служб проверяются отдельно в соответствующих контроллерах.
func protocolReadiness(currentProtocol, proposedProtocol, phase, installed string) string {
	if phase != "adoption" {
		return "none"
	}
	if currentProtocol != protocolUshuaia || proposedProtocol != protocolUshuaia2 {
		return "unknown"
	}
	return octezReadiness(installed, install.OctezVersion,
		[]string{"26.0", "26.1"}, []string{"25.0", "25.1", "25.2", "25.3"})
}

func octezReadiness(installed, pinned string, supported, obsolete []string) string {
	if slices.Contains(supported, installed) {
		return "ready"
	}
	if slices.Contains(obsolete, installed) && slices.Contains(supported, pinned) && octezStatus(installed, pinned) == "available" {
		return "upgrade"
	}
	return "unknown"
}
