package subscription

import "singbox-launcher/core/config/configtypes"

// xrayArrayNodesAndReasons runs the parser of an Xray JSON array the body
// parser uses and keeps the results these tests look at.
func xrayArrayNodesAndReasons(body string, skip []map[string]string) ([]*configtypes.ParsedNode, []string, error) {
	nodes, reasons, _, _, err := parseNodesFromXrayJSONArrayFull(body, skip)
	return nodes, reasons, err
}

func xrayArrayNodes(body string, skip []map[string]string) ([]*configtypes.ParsedNode, error) {
	nodes, _, err := xrayArrayNodesAndReasons(body, skip)
	return nodes, err
}
