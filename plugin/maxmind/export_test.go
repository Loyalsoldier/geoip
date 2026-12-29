package maxmind

import (
	"log"

	"github.com/Loyalsoldier/geoip/lib"
	"github.com/maxmind/mmdbwriter"
)

func (g *geolite2_country_mmdb_out) GetExtraInfo() (map[string]any, error) {
	content, err := g.readSource()
	if err != nil {
		return nil, err
	}
	return g.parseExtraInfo(content)
}

func (g *geolite2_country_mmdb_out) marshalData(writer *mmdbwriter.Tree, entry lib.Entry, extraInfo map[string]any) error {
	db := &mmdbDatabase{writer: writer}
	defer func() {
		for _, message := range db.logs {
			log.Print(message)
		}
	}()

	list := mmdbList{name: entry.GetName(), found: true}
	list.prefixes, list.err = entry.MarshalPrefix(lib.GetIgnoreIPType(g.OnlyIPType))
	return g.insertList(db, list, extraInfo)
}
