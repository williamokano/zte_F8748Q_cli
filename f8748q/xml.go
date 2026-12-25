package f8748q

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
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
	objs, _, err := parseReply(text)
	return objs, err
}

// routerError is an error that the router reports in a reply.
type routerError struct{ id, text, parameter string }

func (e routerError) Error() string {
	return fmt.Sprintf("router error %q (parameter %q)", e.text, e.parameter)
}

// parseReply also returns the names of the encrypted fields of each object.
func parseReply(text string) (objects, map[string][]string, error) {
	root, err := parseXML(text)
	if err != nil {
		return nil, nil, err
	}
	encrypted := map[string][]string{}
	previous := ""
	status := map[string]string{}
	objs := objects{}
	for _, object := range root.Nodes {
		if object.XMLName.Local == "encode" { // describes the object before it
			encrypted[previous] = append(encrypted[previous], strings.Split(object.Text, ",")...)
			continue
		}
		previous = object.XMLName.Local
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
		return nil, nil, routerError{status["IF_ERRORID"], status["IF_ERRORSTR"], status["IF_ERRORPARAM"]}
	}
	return objs, encrypted, nil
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
