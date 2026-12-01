# A model the assistant may use, on the company's own server. The API key
# is a credential.
variable "ai_api_key" {
  type      = string
  sensitive = true
}

resource "testudo_credential" "ai" {
  name             = "ai-gateway"
  type             = "bearer"
  value_wo         = var.ai_api_key
  value_wo_version = 1
}

resource "testudo_ai_endpoint" "local" {
  name        = "local-llm"
  url         = "https://llm.corp.example.org/v1"
  model       = "llama-3.1-70b-instruct"
  location    = "local"
  model_class = "large"
  credential  = testudo_credential.ai.id
  enabled     = true
}
