from fastapi import FastAPI
from pydantic import BaseModel

app = FastAPI(title="NeuralForge AI/ML RAG Starter")


class QueryRequest(BaseModel):
    prompt: str
    top_k: int = 3


@app.get("/health")
def health():
    return {"status": "ok", "stack": ["FastAPI", "VectorDB", "LLM"]}


@app.post("/rag/query")
def rag_query(req: QueryRequest):
    return {"prompt": req.prompt, "top_k": req.top_k, "matches": ["pgvector", "qdrant", "chromadb"]}
