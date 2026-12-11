# Model manager and inspection

The model manager supports repository search, filtered file listings, GGUF
downloads, sharded files, verification, updates, removal, runtime-loaded model
listing, and missing vision-projector checks. Install the modern Hugging Face
CLI first:

```bash
pip install -U huggingface_hub
```

Model-manager commands are release-ready. Commands that contact Hugging Face
require `modelManager.huggingFaceToken` in `induction.yaml`:

```bash
induction model-manager search "reasoning 7B"
induction model-manager list
induction model-manager inspect-card "author/model-GGUF"
induction model-manager download "author/model-GGUF"
induction model-manager check-mmproj
```

The model manager requires `modelManager.modelsPath` in the configuration.
`induction tools preview-pdf --file PATH` extracts local PDF text without contacting
the server.
