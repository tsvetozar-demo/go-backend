package gameOfLife

import (
	"encoding/json"
	"fmt"
	"os"
)

type lifeFormJsonPoint [][2]lifecoord // un/serializing from/to JSON file
type lifeFormMap map[string]lifeFormDef

func readLifeForms() (lifeFormMap, error) {
	data, err := os.ReadFile("config/lifeforms.json")
	if err != nil {
		return nil, err
	}

	var lifeFormJsonPoints map[string]lifeFormJsonPoint

	err = json.Unmarshal(data, &lifeFormJsonPoints)
	if err != nil {
		return nil, err
	}

	lifeFormDefs := make(map[string]lifeFormDef)

	for name, points := range lifeFormJsonPoints {
		//fmt.Println("Life form:", name)

		lf := lifeFormDef{}
		for _, point := range points {
			lf = append(lf, struct{ x, y lifecoord }{x: point[0], y: point[1]})
		}
		lifeFormDefs[name] = lf
	}
	//fmt.Println(lifeFormDefs)
	return lifeFormDefs, nil
}

type arrayEntry [3]interface{}
type startEntry struct {
	x        lifecoord
	y        lifecoord
	lifeForm *lifeFormDef
}

func ReadLifeStart(lifeFormDefs lifeFormMap) ([]startEntry, error) {
	if lifeFormDefs == nil {
		var err error
		lifeFormDefs, err = readLifeForms()
		if err != nil {
			return nil, err
		}
	}
	if lifeFormDefs == nil {
		return []startEntry{}, fmt.Errorf("no life forms are provided or found in lifeforms.json file")
	}

	data, err := os.ReadFile("config/start.json")
	if err != nil {
		return nil, err
	}

	var arrayEntries []arrayEntry

	err = json.Unmarshal(data, &arrayEntries)
	if err != nil {
		return nil, err
	}

	startEntries := []startEntry{}

	for _, arrayEntry := range arrayEntries {
		name, ok := arrayEntry[0].(string)
		if !ok {
			return []startEntry{}, fmt.Errorf("expected string for name")
		}
		x, ok := arrayEntry[1].(float64)
		if !ok {
			return []startEntry{}, fmt.Errorf("expected number for x")
		}
		y, ok := arrayEntry[2].(float64)
		if !ok {
			return []startEntry{}, fmt.Errorf("expected number for y")
		}

		lifeFormDef := lifeFormDefs[name]
		if lifeFormDef == nil {
			return []startEntry{}, fmt.Errorf("life form definition '%s' not found", name)
		}

		startEntries = append(startEntries, startEntry{lifecoord(x), lifecoord(y), &lifeFormDef})
	}
	return startEntries, nil
}
