package com.dynamiccodingservers.shared.model;

public final class RankModel {
    private String playerId;
    private String rankId;
    private int maxPlots;
    private int maxConcurrentPlots;
    private int maxDimensions;
    private String plotSizeTier;

    public String getPlayerId() {
        return playerId;
    }

    public String getRankId() {
        return rankId;
    }

    public int getMaxPlots() {
        return maxPlots;
    }

    public int getMaxConcurrentPlots() {
        return maxConcurrentPlots;
    }

    public int getMaxDimensions() {
        return maxDimensions;
    }

    public String getPlotSizeTier() {
        return plotSizeTier;
    }
}
