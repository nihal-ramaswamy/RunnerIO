package dtoschema

type RunnerResponse struct {
	Game      GameInfo        `json:"game"`
	Polygons  []PolygonData   `json:"polygons"`
	LiveLines []LiveLinesData `json:"liveLines"`
}
