# Manual Técnico: Sistema M.U.M.N.K8s

## 1. Arquitectura General

El sistema **M.U.M.N.K8s** es una arquitectura de microservicios distribuida y orientada a eventos, desplegada sobre un clúster local de Kubernetes (utilizando **Kind**). Su propósito es simular la recepción, procesamiento, almacenamiento y visualización de reportes militares en tiempo real, garantizando escalabilidad, persistencia y observabilidad.

### Diagrama de Arquitectura

![Arquitectura ](./images/arquitectura.png)

### Componentes Principales
1. **Generador de Tráfico (Locust):** Envía reportes militares simulados en formato JSON mediante peticiones HTTP.
2. **Gateway API (Envoy):** Actúa como punto de entrada único, exponiendo la ruta `/grpc-201700698`.
3. **API REST (Rust):** Primer punto de contacto, valida el JSON y lo reenvía internamente.
4. **Servicios en Go (Patrón Sidecar):**
    * **Deployment 1 (Cliente):** Recibe de Rust y actúa como cliente gRPC.
    * **Deployment 2 (Servidor/Writer):** Recibe por gRPC y publica en el broker mediante un sidecar.
5. **Broker (RabbitMQ):** Desacopla la ingesta del procesamiento mediante la cola `war_reports`.
6. **Consumidor (Go):** Extrae mensajes de RabbitMQ, los procesa y los guarda en Valkey.
7. **Almacenamiento (Valkey):** Base de datos en memoria, gestionada por un Operator.
8. **Visualización (Grafana):** Lee de Valkey y muestra el dashboard.
9. **Seguridad (Falco):** Monitorea syscalls y detecta accesos a archivos sensibles.
10. **Registro (Zot):** Almacena todas las imágenes Docker y artefactos OCI construidos localmente.

---

## 2. Configuración de Gateway API y Rutas

En sustitución de un Ingress Controller tradicional, se utilizó **Envoy Gateway** para exponer los servicios.

* **Ruta Configurada:** Se creó un `HTTPRoute` que expone la ruta exacta `/grpc-201700698` (correspondiente al carnet del estudiante) y la redirige al servicio `rust-api-service` en el puerto 8080.
* **Verificación:** El siguiente comando demuestra que la ruta está configurada correctamente:
    ```bash
    kubectl get httproute rust-route -n default -o jsonpath='{.spec.rules[*].matches[*].path}'
    ```
    *(Salida esperada: `{"type":"Exact","value":"/grpc-201700698"}`)*

    ![Ruta  ](./images/route.png)

---

## 3. Flujo de Comunicación REST y gRPC

El flujo de datos interno funciona de la siguiente manera:
1. **REST (Externo):** Locust se comunica con la API en Rust mediante HTTP/JSON a través del Gateway.
2. **gRPC (Interno):** La comunicación entre los servicios de Go (Deployment 1 y 2) se realiza mediante Protocol Buffers (gRPC). El contrato está definido en el archivo `report.proto`, donde el enum `Countries` asegura que solo se envíen códigos de país válidos.
3. **Concurrencia:** Los servicios en Go manejan la concurrencia de forma nativa mediante goroutines y el contexto de gRPC.

![Comunicacion REST grpc](./images/deployments.png)

---

## 4. Uso de RabbitMQ y Consumidor

RabbitMQ actúa como el broker de mensajería principal.
* **Publicación:** El sidecar del Go Deployment 2 publica cada reporte en la cola `war_reports`.
* **Consumo:** El Consumidor (Go) se suscribe a la cola, lee los mensajes y actualiza los contadores y récords en Valkey.
* **Persistencia:** Se utiliza `auto-ack=false` para garantizar que el mensaje se guarde en Valkey antes de ser eliminado de la cola.
![RabbitMQ](./images/rabbitm.png)


---

## 5. HPA (Horizontal Pod Autoscaler)

Se configuró un HPA para el Deployment de la API Rust para garantizar la escalabilidad.
* **Métrica:** Uso de CPU.
* **Umbral:** 30%.
* **Rango:** Mínimo 1 réplica, máximo 3 réplicas.
* **Prueba:** Al ejecutar Locust con 50 usuarios concurrentes, el HPA escaló automáticamente el número de réplicas de 1 a 3 para soportar la carga.

![HPA](./images/hpa.png)

---

## 6. Uso del OCI Artifact en Zot

Como requisito de la rúbrica, se publicó un archivo de entrada como **OCI Artifact** en el registro Zot local (el cual corre en un contenedor externo al clúster).
* **Herramienta:** Se utilizó `oras` para subir el archivo `entrada.txt` (que contiene la descripción del flujo de datos).
* **Comando de publicación:**
    ```bash
    oras push --plain-http localhost:5001/entrada:v1 entrada.txt:text/plain
    ```
* **Verificación:** El catálogo de Zot ahora incluye el repositorio `entrada`.

![ozi en zot](./images/zoncomand.png)
![oci web](./images/ocizot.png)

---

## 7. Diseño y Funcionamiento del Operator (Valkey y Grafana)

Se desarrolló un **Operator basado en Helm** utilizando Operator SDK. Su función es gestionar el ciclo de vida de Valkey y Grafana de forma declarativa.

* **CRDs Definidos:**
    * `ValkeyInstance`: Define el despliegue de Valkey (Deployment, Service, PVC de 1Gi).
    * `GrafanaInstance`: Define el despliegue de Grafana (Deployment, Service, Datasource de Valkey y Dashboard persistente).
* **Reconciliación:** Al aplicar un Custom Resource, el Operator renderiza el Helm chart y crea los recursos en el clúster. Si el pod se elimina, el Operator lo recrea automáticamente.

![valkey grafana](./images/valky-grafana.png)

---

## 8. Falco (Seguridad)

Se instaló **Falco** con el driver `modern_ebpf` para auditar las syscalls del sistema.

* **Regla Personalizada:** Se creó una regla en `falco-custom-rules.yaml` para detectar la apertura del archivo `/etc/shadow`.
* **Simulación:** Se ingresó al pod de Rust y se ejecutó `cat /etc/shadow`. Falco interceptó la llamada al sistema y generó una alerta en tiempo real.

![Falco ](./images/falco.png)

**YAML de la regla personalizada:**
```yaml
customRules:
  custom-rules.yaml: |-
    - rule: Alerta M.U.M.N.K8s - Lectura de /etc/shadow
      desc: Detecta intentos de lectura de /etc/shadow desde el contenedor de Rust
      condition: evt.type = openat and container.name = rust-api and fd.name = /etc/shadow
      output: "ALERTA DE SEGURIDAD M.U.M.N.K8s: El contenedor %container.name (pod %k8s.pod.name) intentó leer %fd.name"
      priority: CRITICAL
      tags: [mumnk8s, security, mitre_credential_access]
```

*[Insertar captura de los logs de Falco mostrando la alerta `Sensitive file opened for reading by non-trusted program`]*

---

## 9. Pruebas de Carga y Análisis de Réplicas

Se realizaron pruebas de carga utilizando **Locust** para validar el rendimiento del sistema.

* **Pruebas con 1 réplica:** El sistema procesó las peticiones, pero la latencia aumentó bajo alta concurrencia (50 usuarios).
* **Pruebas con 2 réplicas (Go Writers/Valkey):** Al aumentar las réplicas de los servicios de Go, la capacidad de respuesta mejoró significativamente, demostrando una mayor tolerancia a fallos y un mejor manejo de la concurrencia.
* **Resultados:** Locust registró un 0% de fallos en las peticiones, y el HPA demostró ser efectivo para escalar la API de Rust.

![HPA](./images/hpa.png)

## YALM REGLAS 
![REGLAS PERSONALIZADAS](./images/reglasYALM.png)

## 10. Conclusiones

El proyecto demostró la implementación exitosa de una arquitectura de microservicios escalable y resiliente en Kubernetes. El uso del Operator simplificó la gestión de servicios complejos como Valkey y Grafana, mientras que la integración de Gateway API y gRPC permitió una comunicación eficiente y moderna entre componentes. La observabilidad y seguridad se garantizaron con Grafana y Falco respectivamente, cumpliendo con todos los estándares de un entorno de producción real.