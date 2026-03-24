package com.dynamiccodingservers.shared.model;

public final class PlotModel {
    private String id;
    private String ownerId;
    private String name;
    private String templateName;
    private String mode;
    private String runtimeState;
    private String startupPhase;
    private String startupMessage;
    private boolean whitelistEnabled;
    private String assignedNode;
    private String serverName;
    private String serverHost;
    private int serverPort;
    private int activePlayerCount;

    public String getId() {
        return id;
    }

    public String getOwnerId() {
        return ownerId;
    }

    public String getName() {
        return name;
    }

    public String getTemplateName() {
        return templateName;
    }

    public String getMode() {
        return mode;
    }

    public String getRuntimeState() {
        return runtimeState;
    }

    public String getStartupPhase() {
        return startupPhase;
    }

    public String getStartupMessage() {
        return startupMessage;
    }

    public boolean isWhitelistEnabled() {
        return whitelistEnabled;
    }

    public String getAssignedNode() {
        return assignedNode;
    }

    public String getServerName() {
        return serverName;
    }

    public String getServerHost() {
        return serverHost;
    }

    public int getServerPort() {
        return serverPort;
    }

    public int getActivePlayerCount() {
        return activePlayerCount;
    }
}
