package account

import "bytes"

// ValidContract проверяет префикс KT1 и контрольную сумму адреса.
func ValidContract(s string) bool {
	return len(s) == 36 && s[:3] == "KT1" && bytes.HasPrefix(checked58(s, 23), []byte{2, 90, 121})
}
