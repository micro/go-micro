package server

import (
	"fmt"
	"reflect"
	"strings"

	"go-micro.dev/v6/internal/toolmeta"
	"go-micro.dev/v6/registry"
)

func extractValue(v reflect.Type, d int) *registry.Value {
	return extractValueWithMetadata(v, d, nil)
}

func extractValueWithMetadata(v reflect.Type, d int, descriptions map[string]string) *registry.Value {
	if d == 3 {
		return nil
	}
	if v == nil {
		return nil
	}

	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}

	arg := &registry.Value{
		Name: v.Name(),
		Type: v.Name(),
	}

	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.PkgPath != "" {
				continue
			}
			val := extractValue(f.Type, d+1)
			if val == nil {
				continue
			}

			// if we can find a json tag use it
			if tags := f.Tag.Get("json"); len(tags) > 0 {
				parts := strings.Split(tags, ",")
				if parts[0] == "-" || parts[0] == "omitempty" {
					continue
				}
				val.Name = parts[0]
			} else {
				val.Name = f.Name
			}

			// if there's no name default it
			if len(val.Name) == 0 {
				val.Name = v.Field(i).Name
			}

			// still no name then continue
			if len(val.Name) == 0 {
				continue
			}

			if descriptions != nil {
				key := toolmeta.RequestDescriptionPrefix + val.Name
				if description := f.Tag.Get("description"); description != "" {
					descriptions[key] = description
				} else {
					delete(descriptions, key)
				}
			}
			arg.Values = append(arg.Values, val)
		}
	case reflect.Slice:
		p := v.Elem()
		if p.Kind() == reflect.Pointer {
			p = p.Elem()
		}
		arg.Type = "[]" + p.Name()
	}

	return arg
}

func extractEndpoint(method reflect.Method) *registry.Endpoint {
	if method.PkgPath != "" {
		return nil
	}

	var rspType, reqType reflect.Type
	var stream bool
	mt := method.Type

	switch mt.NumIn() {
	case 3:
		reqType = mt.In(1)
		rspType = mt.In(2)
	case 4:
		reqType = mt.In(2)
		rspType = mt.In(3)
	default:
		return nil
	}

	// are we dealing with a stream?
	switch rspType.Kind() {
	case reflect.Func, reflect.Interface:
		stream = true
	}

	metadata := make(map[string]string)
	request := extractValueWithMetadata(reqType, 0, metadata)
	response := extractValue(rspType, 0)

	ep := &registry.Endpoint{
		Name:     method.Name,
		Request:  request,
		Response: response,
		Metadata: metadata,
	}

	// set endpoint metadata for stream
	if stream {
		ep.Metadata["stream"] = fmt.Sprintf("%v", stream)
	}

	return ep
}

func extractSubValue(typ reflect.Type) *registry.Value {
	var reqType reflect.Type
	switch typ.NumIn() {
	case 1:
		reqType = typ.In(0)
	case 2:
		reqType = typ.In(1)
	case 3:
		reqType = typ.In(2)
	default:
		return nil
	}
	return extractValue(reqType, 0)
}
