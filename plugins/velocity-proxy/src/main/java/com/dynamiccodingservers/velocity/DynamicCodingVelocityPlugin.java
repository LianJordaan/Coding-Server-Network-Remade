package com.dynamiccodingservers.velocity;

import com.dynamiccodingservers.shared.BackendClient;
import com.dynamiccodingservers.shared.model.PlotModel;
import com.google.inject.Inject;
import com.velocitypowered.api.command.SimpleCommand;
import com.velocitypowered.api.event.Subscribe;
import com.velocitypowered.api.event.connection.PluginMessageEvent;
import com.velocitypowered.api.event.player.KickedFromServerEvent;
import com.velocitypowered.api.event.proxy.ProxyInitializeEvent;
import com.velocitypowered.api.plugin.Plugin;
import com.velocitypowered.api.proxy.Player;
import com.velocitypowered.api.proxy.ProxyServer;
import com.velocitypowered.api.proxy.server.RegisteredServer;
import com.velocitypowered.api.proxy.server.ServerInfo;
import com.velocitypowered.api.proxy.messages.MinecraftChannelIdentifier;
import java.io.ByteArrayInputStream;
import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Optional;
import java.util.Properties;
import net.kyori.adventure.text.Component;
import org.slf4j.Logger;

@Plugin(id = "dynamiccodingvelocity", name = "DynamicCodingVelocity", version = "0.1.0")
public final class DynamicCodingVelocityPlugin {
    private final ProxyServer proxyServer;
    private final Logger logger;
    private final Path dataDirectory;
    private BackendClient backendClient;
    private String hubServerName;
    private MinecraftChannelIdentifier channel;

    @Inject
    public DynamicCodingVelocityPlugin(ProxyServer proxyServer, Logger logger, @com.velocitypowered.api.plugin.annotation.DataDirectory Path dataDirectory) {
        this.proxyServer = proxyServer;
        this.logger = logger;
        this.dataDirectory = dataDirectory;
    }

    @Subscribe
    public void onProxyInitialize(ProxyInitializeEvent event) {
        Properties properties = loadConfig();
        this.backendClient = new BackendClient(properties.getProperty("backendBaseUrl", "http://localhost:8080"));
        this.hubServerName = properties.getProperty("hubServerName", "hub");
        String channelId = properties.getProperty("proxyChannel", "dynamiccodingservers:main");
        String[] channelParts = channelId.split(":", 2);
        if (channelParts.length != 2) {
            throw new IllegalStateException("proxyChannel must be in namespace:path format");
        }
        this.channel = MinecraftChannelIdentifier.create(channelParts[0], channelParts[1]);
        proxyServer.getChannelRegistrar().register(channel);
        proxyServer.getCommandManager().register(proxyServer.getCommandManager().metaBuilder("joinplot").plugin(this).build(), new JoinPlotCommand());
    }

    @Subscribe
    public void onPluginMessage(PluginMessageEvent event) {
        if (!event.getIdentifier().equals(channel)) {
            return;
        }
        event.setResult(PluginMessageEvent.ForwardResult.handled());
        try (DataInputStream input = new DataInputStream(new ByteArrayInputStream(event.getData()))) {
            String action = input.readUTF();
            if (!"JOIN_PLOT".equalsIgnoreCase(action)) {
                return;
            }
            String playerId = input.readUTF();
            String plotId = input.readUTF();
            proxyServer.getPlayer(java.util.UUID.fromString(playerId)).ifPresent(player -> connectToPlot(player, plotId));
        } catch (IOException exception) {
            logger.warn("Failed to read plugin message", exception);
        }
    }

    @Subscribe
    public void onKicked(KickedFromServerEvent event) {
        Optional<RegisteredServer> hub = proxyServer.getServer(hubServerName);
        if (hub.isEmpty()) {
            return;
        }
        event.setResult(KickedFromServerEvent.RedirectPlayer.create(hub.get()));
    }

    private void connectToPlot(Player player, String plotId) {
        try {
            PlotModel plot = backendClient.getPlot(plotId);
            if (plot.getServerHost() == null || plot.getServerHost().isBlank() || plot.getServerPort() <= 0) {
                player.sendMessage(Component.text("Plot is not ready yet."));
                return;
            }
            RegisteredServer server = ensureServer(plot);
            player.createConnectionRequest(server).fireAndForget();
        } catch (Exception exception) {
            player.sendMessage(Component.text("Could not join plot: " + exception.getMessage()));
            logger.warn("Join plot failed", exception);
        }
    }

    private RegisteredServer ensureServer(PlotModel plot) {
        Optional<RegisteredServer> existing = proxyServer.getServer(plot.getServerName());
        if (existing.isPresent()) {
            return existing.get();
        }
        ServerInfo serverInfo = new ServerInfo(plot.getServerName(), new InetSocketAddress(plot.getServerHost(), plot.getServerPort()));
        proxyServer.registerServer(serverInfo);
        return proxyServer.getServer(plot.getServerName()).orElseThrow();
    }

    private Properties loadConfig() {
        Properties properties = new Properties();
        try {
            Files.createDirectories(dataDirectory);
            Path path = dataDirectory.resolve("config.properties");
            if (Files.notExists(path)) {
                properties.setProperty("backendBaseUrl", "http://localhost:8080");
                properties.setProperty("hubServerName", "hub");
                properties.setProperty("proxyChannel", "dynamiccodingservers:main");
                try (OutputStream output = Files.newOutputStream(path)) {
                    properties.store(output, "Dynamic Coding Velocity config");
                }
            }
            try (InputStream input = Files.newInputStream(path)) {
                properties.load(input);
            }
        } catch (IOException exception) {
            logger.warn("Could not load config", exception);
        }
        return properties;
    }

    private final class JoinPlotCommand implements SimpleCommand {
        @Override
        public void execute(Invocation invocation) {
            if (!(invocation.source() instanceof Player player)) {
                invocation.source().sendMessage(Component.text("Players only."));
                return;
            }
            if (invocation.arguments().length < 1) {
                player.sendMessage(Component.text("Usage: /joinplot <plotId>"));
                return;
            }
            connectToPlot(player, invocation.arguments()[0]);
        }
    }
}
