package utils

func GetString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func GetInt(v interface{}) int {
	if i, ok := v.(int); ok {
		return i
	}
	return 0
}

func Min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
