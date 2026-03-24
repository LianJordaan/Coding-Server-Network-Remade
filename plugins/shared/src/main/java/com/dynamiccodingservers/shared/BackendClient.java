package com.dynamiccodingservers.shared;

import com.dynamiccodingservers.shared.model.AccessResponse;
import com.dynamiccodingservers.shared.model.PlayerEntitlements;
import com.dynamiccodingservers.shared.model.PlotModel;
import com.google.gson.Gson;
import com.google.gson.JsonObject;
import com.google.gson.reflect.TypeToken;
import java.io.IOException;
import java.lang.reflect.Type;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.List;
import java.util.Map;

public final class BackendClient {
    private static final Type PLOT_LIST_TYPE = new TypeToken<List<PlotModel>>() {}.getType();

    private final HttpClient httpClient;
    private final Gson gson;
    private final String baseUrl;

    public BackendClient(String baseUrl) {
        this.httpClient = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(10))
            .build();
        this.gson = new Gson();
        this.baseUrl = trimSlash(baseUrl);
    }

    public List<PlotModel> listPlots(String ownerId) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots?ownerId=" + encode(ownerId)).GET().build();
        HttpResponse<String> response = send(request);
        return gson.fromJson(response.body(), PLOT_LIST_TYPE);
    }

    public PlotModel createPlot(String ownerId, String name, String templateName) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots")
            .POST(jsonBody(Map.of("ownerId", ownerId, "name", name, "templateName", templateName == null ? "default" : templateName)))
            .build();
        HttpResponse<String> response = send(request);
        return gson.fromJson(response.body(), PlotModel.class);
    }

    public JsonObject startPlot(String plotId) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId + "/start")
            .POST(jsonBody(Map.of()))
            .build();
        HttpResponse<String> response = send(request);
        return gson.fromJson(response.body(), JsonObject.class);
    }

    public JsonObject stopPlot(String plotId) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId + "/stop")
            .POST(jsonBody(Map.of()))
            .build();
        HttpResponse<String> response = send(request);
        return gson.fromJson(response.body(), JsonObject.class);
    }

    public JsonObject deletePlot(String plotId) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId)
            .DELETE()
            .build();
        HttpResponse<String> response = send(request);
        return gson.fromJson(response.body(), JsonObject.class);
    }

    public PlotModel getPlot(String plotId) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId).GET().build();
        HttpResponse<String> response = send(request);
        JsonObject root = gson.fromJson(response.body(), JsonObject.class);
        if (root.has("plot")) {
            return gson.fromJson(root.getAsJsonObject("plot"), PlotModel.class);
        }
        return gson.fromJson(response.body(), PlotModel.class);
    }

    public void setPlotMode(String plotId, String mode) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId + "/mode")
            .POST(jsonBody(Map.of("mode", mode)))
            .build();
        send(request);
    }

    public void setWhitelist(String plotId, boolean enabled) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId + "/whitelist")
            .POST(jsonBody(Map.of("enabled", enabled)))
            .build();
        send(request);
    }

    public void addMember(String plotId, String playerId, String role) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId + "/members")
            .POST(jsonBody(Map.of("playerId", playerId, "role", role)))
            .build();
        send(request);
    }

    public void assignAddon(String plotId, String playerId, String addonId, int quantity) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId + "/addons")
            .POST(jsonBody(Map.of("playerId", playerId, "addonId", addonId, "quantity", quantity)))
            .build();
        send(request);
    }

    public PlayerEntitlements getPlayerEntitlements(String playerId) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/players/" + encode(playerId)).GET().build();
        HttpResponse<String> response = send(request);
        return gson.fromJson(response.body(), PlayerEntitlements.class);
    }

    public AccessResponse getPlotAccess(String plotId, String playerId) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId + "/access?playerId=" + encode(playerId)).GET().build();
        HttpResponse<String> response = send(request);
        return gson.fromJson(response.body(), AccessResponse.class);
    }

    public void reportActivity(String plotId, int playerCount) throws IOException, InterruptedException {
        HttpRequest request = request("/api/v1/plots/" + plotId + "/activity")
            .POST(jsonBody(Map.of("playerCount", playerCount)))
            .build();
        send(request);
    }

    private HttpRequest.Builder request(String path) {
        return HttpRequest.newBuilder()
            .uri(URI.create(baseUrl + path))
            .timeout(Duration.ofSeconds(15))
            .header("Content-Type", "application/json");
    }

    private HttpResponse<String> send(HttpRequest request) throws IOException, InterruptedException {
        HttpResponse<String> response = httpClient.send(request, HttpResponse.BodyHandlers.ofString());
        if (response.statusCode() >= 400) {
            throw new IOException("backend request failed: " + response.statusCode() + " " + response.body());
        }
        return response;
    }

    private HttpRequest.BodyPublisher jsonBody(Map<String, ?> body) {
        return HttpRequest.BodyPublishers.ofString(gson.toJson(body));
    }

    private static String trimSlash(String value) {
        if (value.endsWith("/")) {
            return value.substring(0, value.length() - 1);
        }
        return value;
    }

    private static String encode(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8);
    }
}
