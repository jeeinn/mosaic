package jobs

import queueadapter "mosaic/adapters/queue"

var All = []any{
	queueadapter.RunSingleAgentJob{},
	queueadapter.IntegrityInspectionJob{},
	queueadapter.CloneGCJob{},
}
