package f8748q

import (
	"encoding/xml"
	"errors"
	"fmt"
)

type node struct {
	XMLName xml.Name
	Text    string `xml:",chardata"`
	Nodes   []node `xml:",any"`
}

// objects maps an object name to its instances, each a map of fields.
type objects map[string][]map[string]string

func parseXML(text string) (node, error) {
	var root node
	if err := xml.Unmarshal([]byte(text), &root); err != nil {
		return node{}, errors.New("router did not return XML (was the session ended by another login?)")
	}
	return root, nil
}

func parseObjects(text string) (objects, error) {
	root, err := parseXML(text)
	if err != nil {
		return nil, err
	}
	status := map[string]string{}
	objs := objects{}
	for _, object := range root.Nodes {
		status[object.XMLName.Local] = object.Text
		for _, instance := range object.Nodes {
			if instance.XMLName.Local != "Instance" {
				continue
			}
			fields := map[string]string{}
			name := ""
			for _, n := range instance.Nodes {
				switch n.XMLName.Local {
				case "ParaName":
					name = n.Text
				case "ParaValue":
					fields[name] = n.Text
				}
			}
			objs[object.XMLName.Local] = append(objs[object.XMLName.Local], fields)
		}
	}
	if status["IF_ERRORSTR"] != "SUCC" {
		return nil, fmt.Errorf("router error %q (parameter %q)", status["IF_ERRORSTR"], status["IF_ERRORPARAM"])
	}
	return objs, nil
}

// find returns the instance with the given _InstID, or nil.
func (o objects) find(object, id string) map[string]string {
	for _, instance := range o[object] {
		if instance["_InstID"] == id {
			return instance
		}
	}
	return nil
}
