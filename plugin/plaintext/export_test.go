package plaintext

import "github.com/Loyalsoldier/geoip/lib"

func (t *text_out) marshalBytes(entry lib.Entry) ([]byte, error) {
	prefixes, err := entry.MarshalPrefix(lib.GetIgnoreIPType(t.OnlyIPType))
	if err != nil {
		return nil, err
	}
	return t.marshalPrefixes(prefixes)
}
