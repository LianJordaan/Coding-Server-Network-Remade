package com.dynamiccodingservers.hub;

import com.dynamiccodingservers.shared.BackendClient;
import com.dynamiccodingservers.shared.model.PlotModel;
import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.util.List;
import java.util.Locale;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.plugin.java.JavaPlugin;

public final class DynamicCodingHubPlugin extends JavaPlugin implements Listener {
    private BackendClient backendClient;
    private String proxyChannel;
    private String plotTemplate;
    private int joinPollTicks;
    private int joinPollAttempts;

    @Override
    public void onEnable() {
        saveDefaultConfig();
        this.backendClient = new BackendClient(getConfig().getString("backendBaseUrl", "http://localhost:8080"));
        this.proxyChannel = getConfig().getString("proxyChannel", "dynamiccodingservers:main");
        this.plotTemplate = getConfig().getString("plotTemplate", "default");
        this.joinPollTicks = getConfig().getInt("joinPollTicks", 20);
        this.joinPollAttempts = getConfig().getInt("joinPollAttempts", 30);
        getServer().getMessenger().registerOutgoingPluginChannel(this, proxyChannel);
        getServer().getPluginManager().registerEvents(this, this);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        if (!(sender instanceof Player player)) {
            sender.sendMessage("Players only.");
            return true;
        }
        return switch (command.getName().toLowerCase(Locale.ROOT)) {
            case "plots" -> handlePlots(player);
            case "plotcreate" -> handleCreate(player, args);
            case "plotdelete" -> handleDelete(player, args);
            case "plotmode" -> handleMode(player, args);
            case "plotwhitelist" -> handleWhitelist(player, args);
            default -> false;
        };
    }

    @EventHandler
    public void onInventoryClick(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        if (!"Your Plots".equals(PlainTextComponentSerializer.plainText().serialize(event.getView().title()))) {
            return;
        }
        event.setCancelled(true);
        ItemStack clicked = event.getCurrentItem();
        if (clicked == null || clicked.getType().isAir()) {
            return;
        }
        ItemMeta meta = clicked.getItemMeta();
        if (meta == null || !meta.hasLore() || meta.lore() == null || meta.lore().isEmpty()) {
            return;
        }
        String plotId = PlainTextComponentSerializer.plainText().serialize(meta.lore().get(0));
        player.closeInventory();
        startAndJoin(player, plotId);
    }

    private boolean handlePlots(Player player) {
        try {
            List<PlotModel> plots = backendClient.listPlots(player.getUniqueId().toString());
            Inventory inventory = Bukkit.createInventory(null, 54, Component.text("Your Plots"));
            int slot = 0;
            for (PlotModel plot : plots) {
                ItemStack item = new ItemStack(Material.GRASS_BLOCK);
                ItemMeta meta = item.getItemMeta();
                meta.displayName(Component.text(plot.getName()));
                meta.lore(List.of(
                    Component.text(plot.getId()),
                    Component.text("Mode: " + plot.getMode()),
                    Component.text("State: " + plot.getRuntimeState()),
                    Component.text("Startup: " + describeStartup(plot)),
                    Component.text("Whitelist: " + plot.isWhitelistEnabled())
                ));
                item.setItemMeta(meta);
                inventory.setItem(slot++, item);
            }
            if (slot == 0) {
                player.sendMessage(Component.text("You do not have any plots yet. Use /plotcreate <name>."));
                return true;
            }
            player.openInventory(inventory);
        } catch (Exception exception) {
            player.sendMessage(Component.text("Could not load plots: " + exception.getMessage()));
            getLogger().warning("Load plots failed: " + exception.getMessage());
        }
        return true;
    }

    private boolean handleCreate(Player player, String[] args) {
        if (args.length == 0) {
            player.sendMessage(Component.text("Usage: /plotcreate <name>"));
            return true;
        }
        String name = String.join(" ", args);
        try {
            PlotModel plot = backendClient.createPlot(player.getUniqueId().toString(), name, plotTemplate);
            player.sendMessage(Component.text("Created plot " + plot.getName() + " (" + plot.getId() + ")"));
            startAndJoin(player, plot.getId());
        } catch (Exception exception) {
            player.sendMessage(Component.text("Create failed: " + exception.getMessage()));
        }
        return true;
    }

    private boolean handleMode(Player player, String[] args) {
        if (args.length < 2) {
            player.sendMessage(Component.text("Usage: /plotmode <plotId> <play|dev|build>"));
            return true;
        }
        try {
            backendClient.setPlotMode(args[0], args[1]);
            player.sendMessage(Component.text("Updated plot mode."));
        } catch (Exception exception) {
            player.sendMessage(Component.text("Mode update failed: " + exception.getMessage()));
        }
        return true;
    }

    private boolean handleDelete(Player player, String[] args) {
        if (args.length < 1) {
            player.sendMessage(Component.text("Usage: /plotdelete <plotId|plotName>"));
            return true;
        }
        try {
            String resolvedPlotId = resolveOwnedPlotId(player, args[0]);
            backendClient.deletePlot(resolvedPlotId);
            player.sendMessage(Component.text("Deleted plot " + args[0] + " (" + resolvedPlotId + ")."));
        } catch (Exception exception) {
            player.sendMessage(Component.text("Delete failed: " + exception.getMessage()));
        }
        return true;
    }

    private boolean handleWhitelist(Player player, String[] args) {
        if (args.length < 2) {
            player.sendMessage(Component.text("Usage: /plotwhitelist <plotId> <true|false>"));
            return true;
        }
        try {
            backendClient.setWhitelist(args[0], Boolean.parseBoolean(args[1]));
            player.sendMessage(Component.text("Updated whitelist setting."));
        } catch (Exception exception) {
            player.sendMessage(Component.text("Whitelist update failed: " + exception.getMessage()));
        }
        return true;
    }

    private void startAndJoin(Player player, String plotId) {
        try {
            getLogger().info("Start requested for plot " + plotId + " by " + player.getUniqueId());
            backendClient.startPlot(plotId);
            player.sendMessage(Component.text("Starting plot " + plotId + "... tracking startup progress."));
            pollUntilReady(player, plotId, 0);
        } catch (Exception exception) {
            getLogger().warning("Start failed for plot " + plotId + ": " + exception.getMessage());
            player.sendMessage(Component.text("Start failed: " + exception.getMessage()));
        }
    }

    private void pollUntilReady(Player player, String plotId, int attempt) {
        if (attempt >= joinPollAttempts) {
	        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
	            try {
	                PlotModel plot = backendClient.getPlot(plotId);
	                if ("ready".equalsIgnoreCase(plot.getRuntimeState()) || "active".equalsIgnoreCase(plot.getRuntimeState())) {
	                    Bukkit.getScheduler().runTask(this, () -> sendJoinRequest(player, plotId));
	                    return;
	                }
	                String statusText = describeStartup(plot);
	                Bukkit.getScheduler().runTask(this, () -> player.sendMessage(Component.text("Plot is still " + statusText + ". Try again in a few seconds.")));
	            } catch (Exception exception) {
	                Bukkit.getScheduler().runTask(this, () -> player.sendMessage(Component.text("Plot is still starting. Try again in a few seconds.")));
	            }
	        });
            return;
        }
        Bukkit.getScheduler().runTaskLaterAsynchronously(this, () -> {
            try {
                PlotModel plot = backendClient.getPlot(plotId);
                getLogger().info("Polling plot " + plotId + ": state=" + plot.getRuntimeState() + ", startupPhase=" + plot.getStartupPhase() + ", startupMessage=" + plot.getStartupMessage() + ", host=" + plot.getServerHost() + ", port=" + plot.getServerPort());
                if ("ready".equalsIgnoreCase(plot.getRuntimeState()) || "active".equalsIgnoreCase(plot.getRuntimeState())) {
                    Bukkit.getScheduler().runTask(this, () -> sendJoinRequest(player, plotId));
                    return;
                }
            } catch (Exception exception) {
                getLogger().warning("Plot poll failed: " + exception.getMessage());
            }
            pollUntilReady(player, plotId, attempt + 1);
        }, joinPollTicks);
    }

    private void sendJoinRequest(Player player, String plotId) {
        try {
            ByteArrayOutputStream bytes = new ByteArrayOutputStream();
            DataOutputStream out = new DataOutputStream(bytes);
            out.writeUTF("JOIN_PLOT");
            out.writeUTF(player.getUniqueId().toString());
            out.writeUTF(plotId);
            player.sendPluginMessage(this, proxyChannel, bytes.toByteArray());
            player.sendMessage(Component.text("Joining plot..."));
        } catch (IOException exception) {
            player.sendMessage(Component.text("Could not contact proxy: " + exception.getMessage()));
        }
    }

    private String resolveOwnedPlotId(Player player, String identifier) throws IOException, InterruptedException {
        List<PlotModel> plots = backendClient.listPlots(player.getUniqueId().toString());
        PlotModel exactIdMatch = null;
        PlotModel exactNameMatch = null;
        int sameNameCount = 0;
        for (PlotModel plot : plots) {
            if (plot.getId().equalsIgnoreCase(identifier)) {
                exactIdMatch = plot;
                break;
            }
            if (plot.getName().equalsIgnoreCase(identifier)) {
                exactNameMatch = plot;
                sameNameCount++;
            }
        }
        if (exactIdMatch != null) {
            return exactIdMatch.getId();
        }
        if (sameNameCount == 1 && exactNameMatch != null) {
            return exactNameMatch.getId();
        }
        if (sameNameCount > 1) {
            throw new IOException("multiple plots match that name; use the plot UUID instead");
        }
        throw new IOException("no owned plot matches '" + identifier + "'");
    }

    private String describeStartup(PlotModel plot) {
        String phase = plot.getStartupPhase();
        String message = plot.getStartupMessage();
        if (message != null && !message.isBlank()) {
            return message;
        }
        if (phase == null || phase.isBlank()) {
            return plot.getRuntimeState();
        }
        return phase;
    }
}
