package main

import (
	"log"
	"missioncontrol/backend/analysis"
	"missioncontrol/backend/hub"
	"missioncontrol/backend/missioncontrol"
	"missioncontrol/backend/parser"
	"missioncontrol/backend/stream"
	"missioncontrol/backend/tiles"
	"net/http"
)

func main() {
	s := stream.NewStreamManager()
	p := parser.NewParser()
	mc := missioncontrol.NewLiveMissionControl()
	h := hub.NewHub()

	go s.Run()
	go p.Run()
	go mc.Run()
	go h.Run()

	http.HandleFunc("/ws", h.WSHandler)
	http.HandleFunc("/api/logs/csv", hub.CSVHandler)
	http.HandleFunc("/api/logs/series", hub.AnalysisHandler(analysis.ServeOverview))
	http.HandleFunc("/api/logs/window", hub.AnalysisHandler(analysis.ServeWindow))
	http.HandleFunc("/api/logs/stats", hub.AnalysisHandler(analysis.ServeStats))
	http.HandleFunc("/api/logs/correlate", hub.AnalysisHandler(analysis.ServeCorrelate))
	http.HandleFunc("/api/logs/notes", hub.NotesHandler)
	http.HandleFunc("/api/hydrotest/results", hub.HydrotestResultsHandler)
	http.HandleFunc("/api/logs/import", h.ImportHandler)
	http.HandleFunc("/api/training/progress", hub.TrainingHandler)
	http.HandleFunc("GET /api/tiles/{z}/{x}/{y}", tiles.Handler)
	log.Println("Mission Control Hub starting on :8080/ws")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
