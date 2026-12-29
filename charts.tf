resource "helm_release" "envoy-gateway" {
  name = "envoy-gateway"
  repository = "oci://docker.io/envoyproxy"
  chart = "gateway-helm"
  version = "1.10.1"
 
  namespace = var.gw_namespace
}

resource "helm_release" "argocd" {
  name       = "argocd"
  repository = "https://argoproj.github.io/argo-helm"
  chart      = "argo-cd"
  version    = "10.20.14"

  namespace =  var.argocd_namespace
  
  values = [
    "${file("${path.module}/configs/argocd.yaml")}",
  ]

  depends_on = [ helm_release.envoy-gateway ]
}


resource "kubectl_manifest" "appofapps" {
  yaml_body =  <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: app-of-apps
  namespace: argocd
spec:
  project: default
  source:
    repoURL: https://github.com/chazapp/o11y
    targetRevision: master
    path: argocd
    helm:
      releaseName: app-of-apps 
  destination:
    server: https://kubernetes.default.svc
    namespace: argocd
  syncPolicy:
    automated:
      enabled: true
YAML
  depends_on = [ helm_release.argocd ]
}

resource "kubernetes_config_map" "alloy-config" {
  metadata {
    name = "alloy-config"
    namespace = var.tools_namespace
  }
  data = {
    config = "${file("${path.module}/configs/alloy/config.alloy")}"
  }
}

