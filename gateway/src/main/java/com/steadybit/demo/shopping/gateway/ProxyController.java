package com.steadybit.demo.shopping.gateway;

import jakarta.servlet.http.HttpServletRequest;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseBody;
import org.springframework.web.client.RestClient;
import org.springframework.web.servlet.view.RedirectView;

import java.net.URI;
import java.net.URISyntaxException;
import java.nio.charset.StandardCharsets;
import java.util.Map;

@Controller
public class ProxyController {
    private final RestClient restClient;

    @Value("${rest.endpoint.checkout}")
    private String urlCheckout;

    @Value("${rest.endpoint.inventory}")
    private String urlInventory;

    public ProxyController(RestClient.Builder restClientBuilder) {
        this.restClient = restClientBuilder.build();
    }

    @RequestMapping("/") public RedirectView indexRedirect() {
        return new RedirectView("/index.html");
    }

    @RequestMapping("/checkout/**")
    @ResponseBody
    public ResponseEntity<?> proxyCheckout(
            @RequestBody(required = false) String body,
            @RequestHeader HttpHeaders headers, HttpMethod method, HttpServletRequest request) throws URISyntaxException {
        return proxyRequest(body, headers, method, request, urlCheckout, "/checkout");
    }

    @RequestMapping("/inventory/**")
    @ResponseBody
    public ResponseEntity<?> proxyInventory(
            @RequestBody(required = false) String body,
            @RequestHeader HttpHeaders headers, HttpMethod method, HttpServletRequest request) throws URISyntaxException {
        return proxyRequest(body, headers, method, request, urlInventory, "/inventory");
    }

    private ResponseEntity<?> proxyRequest(String body, HttpHeaders headers, HttpMethod method, HttpServletRequest request, String baseUrl, String proxyPath)
            throws URISyntaxException {
        // An empty endpoint means the service is not deployed (e.g. the chart's lite mode).
        if (baseUrl == null || baseUrl.isBlank()) {
            return ResponseEntity.status(HttpStatus.SERVICE_UNAVAILABLE)
                    .contentType(MediaType.APPLICATION_JSON)
                    .body(Map.of("status", HttpStatus.SERVICE_UNAVAILABLE.value(),
                            "error", proxyPath.substring(1) + " is not deployed",
                            "path", request.getRequestURI()));
        }
        var path = request.getRequestURI();
        if (path.startsWith(proxyPath)) {
            path = path.substring(proxyPath.length());
        }
        if (path.startsWith("/") && baseUrl.endsWith("/")) {
            path = path.substring(1);
        }
        if (request.getQueryString() != null) {
            path += "?" + request.getQueryString();
        }
        var uri = new URI(baseUrl + path);
        var requestSpec = restClient.method(method)
                .uri(uri)
                .headers(h -> h.addAll(headers));
        if (body != null) {
            requestSpec.body(body);
        }
        return requestSpec.exchange((req, response) -> {
            var responseBody = new String(response.getBody().readAllBytes(), StandardCharsets.UTF_8);
            return ResponseEntity.status(response.getStatusCode())
                    .headers(response.getHeaders())
                    .body(responseBody);
        });
    }
}