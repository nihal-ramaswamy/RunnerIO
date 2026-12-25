package services

import "github.com/nihal-ramaswamy/RunnerIO/internal/constants"

type DistanceFuncType = func(lat1 float64, lng1 float64, lat2 float64, lng2 float64) float64

type RunProcessorConfig struct {
	DistanceFunc            DistanceFuncType
	DoSecondsForCycleCheck  bool
	NumSecondsForCycle      int64
	MetersThresholdForCycle float64
	MinLoopDistanceMeters   float64 // 0 turns the check off
}

// GameConfig returns the settings that real games use.
func GameConfig() RunProcessorConfig {
	return RunProcessorConfig{
		DistanceFunc:            distance,
		NumSecondsForCycle:      10,
		DoSecondsForCycleCheck:  true,
		MetersThresholdForCycle: 10,
		MinLoopDistanceMeters:   constants.MIN_LOOP_DISTANCE_METERS,
	}
}

func NewRunProcessorConfig(distanceFunc DistanceFuncType, doSecondsForCycleCheck bool, numSecondsForCycle int64, metersThresholdForCycle float64) RunProcessorConfig {
	return RunProcessorConfig{
		DistanceFunc:            distanceFunc,
		DoSecondsForCycleCheck:  doSecondsForCycleCheck,
		NumSecondsForCycle:      numSecondsForCycle,
		MetersThresholdForCycle: metersThresholdForCycle,
	}
}
