resource "kubernetes_namespace" "services_namespace" {
  metadata {
    name = "services"
  }
}

resource "kubernetes_namespace" "tools_namespace" {
  metadata {
    name = var.tools_namespace
  }
}

resource "kubernetes_namespace" "eg-namespace" {
  metadata {
    name = var.gw_namespace
  }
}


resource "kubernetes_namespace" "argocd_namespace" {
  metadata {
    name = var.argocd_namespace
  }
}
