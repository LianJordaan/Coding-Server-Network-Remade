package com.dynamiccodingservers.plot;

import com.dynamiccodingservers.shared.BackendClient;
import com.dynamiccodingservers.shared.model.AccessResponse;
import com.dynamiccodingservers.shared.model.PlotModel;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.player.PlayerSwapHandItemsEvent;
import org.bukkit.plugin.java.JavaPlugin;

public final class DynamicCodingPlotPlugin extends JavaPlugin implements Listener {
    private BackendClient backendClient;
    private String plotId;
    private String playWorldName;
    private String codingWorldName;
    private volatile String currentMode;
    private final Map<UUID, Boolean> devAccess = new ConcurrentHashMap<>();

    @Override
    public void onEnable() {
        saveDefaultConfig();
        this.backendClient = new BackendClient(getConfig().getString("backendBaseUrl", "http://localhost:8080"));
        this.plotId = getConfig().getString("plotId", "unset");
        this.playWorldName = getConfig().getString("playWorldName", "play");
        this.codingWorldName = getConfig().getString("codingWorldName", "coding");
        if ("unset".equalsIgnoreCase(plotId)) {
            getLogger().warning("plotId is unset; backend integration will not work correctly.");
        }
        ensureWorlds();
        refreshMode();
        getServer().getPluginManager().registerEvents(this, this);
        long activityTicks = getConfig().getLong("activityReportTicks", 200L);
        long modeTicks = getConfig().getLong("modeRefreshTicks", 100L);
        Bukkit.getScheduler().runTaskTimerAsynchronously(this, this::reportActivity, activityTicks, activityTicks);
        Bukkit.getScheduler().runTaskTimerAsynchronously(this, this::refreshMode, modeTicks, modeTicks);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        if (!(sender instanceof Player player)) {
            sender.sendMessage("Players only.");
            return true;
        }
        return switch (command.getName().toLowerCase()) {
            case "plotdevswap" -> handleSwap(player);
            case "plotinfo" -> handleInfo(player);
            default -> false;
        };
    }

    @EventHandler
    public void onJoin(PlayerJoinEvent event) {
        Player player = event.getPlayer();
        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
            try {
                AccessResponse access = backendClient.getPlotAccess(plotId, player.getUniqueId().toString());
                devAccess.put(player.getUniqueId(), access.isDevAccess());
                if (!access.isAllowed()) {
                    Bukkit.getScheduler().runTask(this, () -> player.kick(Component.text("You do not have access to this plot right now.")));
                    return;
                }
                Bukkit.getScheduler().runTask(this, () -> applyModeToPlayer(player));
            } catch (Exception exception) {
                getLogger().warning("Access check failed: " + exception.getMessage());
                Bukkit.getScheduler().runTask(this, () -> player.kick(Component.text("Could not verify plot access.")));
            }
        });
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        devAccess.remove(event.getPlayer().getUniqueId());
    }

    @EventHandler
    public void onSwapHands(PlayerSwapHandItemsEvent event) {
        Player player = event.getPlayer();
        if (!"dev".equalsIgnoreCase(currentMode)) {
            return;
        }
        if (!Boolean.TRUE.equals(devAccess.get(player.getUniqueId()))) {
            return;
        }
        event.setCancelled(true);
        swapWorld(player);
    }

    private boolean handleSwap(Player player) {
        if (!"dev".equalsIgnoreCase(currentMode)) {
            player.sendMessage(Component.text("This plot is not in dev mode."));
            return true;
        }
        if (!Boolean.TRUE.equals(devAccess.get(player.getUniqueId()))) {
            player.sendMessage(Component.text("You do not have dev access."));
            return true;
        }
        swapWorld(player);
        return true;
    }

    private boolean handleInfo(Player player) {
        player.sendMessage(Component.text("Plot " + plotId + " mode=" + currentMode + " world=" + player.getWorld().getName()));
        return true;
    }

    private void ensureWorlds() {
        if (Bukkit.getWorld(playWorldName) == null) {
            Bukkit.createWorld(new WorldCreator(playWorldName));
        }
        if (Bukkit.getWorld(codingWorldName) == null) {
            Bukkit.createWorld(new WorldCreator(codingWorldName));
        }
    }

    private void refreshMode() {
        try {
            PlotModel plot = backendClient.getPlot(plotId);
            this.currentMode = plot.getMode();
            Bukkit.getScheduler().runTask(this, () -> Bukkit.getOnlinePlayers().forEach(this::applyModeToPlayer));
        } catch (Exception exception) {
            getLogger().warning("Mode refresh failed: " + exception.getMessage());
        }
    }

    private void applyModeToPlayer(Player player) {
        World playWorld = Bukkit.getWorld(playWorldName);
        World codingWorld = Bukkit.getWorld(codingWorldName);
        if (playWorld == null || codingWorld == null) {
            return;
        }
        switch (currentMode == null ? "play" : currentMode) {
            case "build" -> {
                player.setGameMode(GameMode.CREATIVE);
                if (!player.getWorld().equals(playWorld)) {
                    player.teleport(playWorld.getSpawnLocation());
                }
            }
            case "dev" -> {
                player.setGameMode(GameMode.CREATIVE);
                if (!Boolean.TRUE.equals(devAccess.get(player.getUniqueId())) && !player.getWorld().equals(playWorld)) {
                    player.teleport(playWorld.getSpawnLocation());
                }
            }
            default -> {
                player.setGameMode(GameMode.ADVENTURE);
                if (!player.getWorld().equals(playWorld)) {
                    player.teleport(playWorld.getSpawnLocation());
                }
            }
        }
    }

    private void swapWorld(Player player) {
        World playWorld = Bukkit.getWorld(playWorldName);
        World codingWorld = Bukkit.getWorld(codingWorldName);
        if (playWorld == null || codingWorld == null) {
            return;
        }
        if (player.getWorld().equals(playWorld)) {
            player.teleport(codingWorld.getSpawnLocation());
            player.sendMessage(Component.text("Moved to coding world."));
            return;
        }
        player.teleport(playWorld.getSpawnLocation());
        player.sendMessage(Component.text("Moved to play world."));
    }

    private void reportActivity() {
        try {
            backendClient.reportActivity(plotId, Bukkit.getOnlinePlayers().size());
        } catch (Exception exception) {
            getLogger().warning("Activity report failed: " + exception.getMessage());
        }
    }
}
