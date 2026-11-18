package httpapi

import (
	"net/url"
	"strconv"
)

func parsePagination(rawQuery string) (limit, offset int, status string, ok bool) {
	params, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, 0, "", false
	}
	limit = 20
	for key, values := range params {
		if len(values) != 1 {
			return 0, 0, "", false
		}
		value := values[0]
		if value == "" {
			return 0, 0, "", false
		}
		if key == "status" {
			if value != "new" && value != "cancelled" {
				return 0, 0, "", false
			}
			status = value
			continue
		}
		if key != "limit" && key != "offset" {
			return 0, 0, "", false
		}
		for _, digit := range value {
			if digit < '0' || digit > '9' {
				return 0, 0, "", false
			}
		}
		number, err := strconv.Atoi(value)
		if err != nil {
			return 0, 0, "", false
		}
		if key == "limit" {
			if number < 1 || number > 100 {
				return 0, 0, "", false
			}
			limit = number
		} else {
			offset = number
		}
	}
	return limit, offset, status, true
}
