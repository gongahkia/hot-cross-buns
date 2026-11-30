package localmodel

const RecallModelID = "embeddinggemma"
const RecallTag = "embeddinggemma:latest"

// RecallModel is downloadable by the runtime and stays out of the chat catalog.
func RecallModel() Model {
	return Model{ID: RecallModelID, Name: "EmbeddingGemma", OllamaModel: RecallTag,
		SourceURL: "https://ollama.com/library/embeddinggemma", Download: "622 MB", DownloadBytes: 622000000}
}
