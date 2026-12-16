package httpx

import (
	"errors"
	"net/url"
	"strconv"
)

func QueryInt(query url.Values, key string, defaultValue int) (int, error) {
	values, ok := query[key]
	if !ok {
		return defaultValue, nil
	}

	if len(values) != 1 {
		return defaultValue, errors.New("query parameter must occur exactly once")
	}

	valueInt, err := strconv.Atoi(values[0])
	if err != nil {
		return defaultValue, err
	}

	return valueInt, nil
}

func QueryString(query url.Values, key, defaultValue string) (string, error) {
	values, ok := query[key]
	if !ok {
		return defaultValue, nil
	}

	if len(values) != 1 {
		return defaultValue, errors.New("query parameter must occur exactly once")
	}

	valueString := values[0]

	return valueString, nil
}
