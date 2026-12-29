resource "null_resource" "keygen" {
  provisioner "local-exec" {
    command = <<EOT
      go install github.com/go-jose/go-jose/v4/jose-util@latest
      mkdir -p .runtime/ && cd .runtime
      jose-util generate-key -use sig -alg RS256
      mv jwk-*-priv.json privateKey.json
      mv jwk-*-pub.json publicKey.json
    EOT
  }
}

data "external" "keygen" {
  depends_on = [ null_resource.keygen ]

  program = ["bash", "-c", "./scripts/tf-get-jwt-keys.sh"]
}


resource "kubernetes_secret" "auth" {
  metadata {
    name = "auth-jwt-keys"
    namespace = "services"
  }
  type = "Opaque"
  binary_data = {
    "private.json" = data.external.keygen.result.privateKey
    "public.json" = data.external.keygen.result.publicKey
  }
}