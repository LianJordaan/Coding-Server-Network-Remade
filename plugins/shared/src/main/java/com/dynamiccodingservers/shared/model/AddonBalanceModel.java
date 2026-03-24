package com.dynamiccodingservers.shared.model;

public final class AddonBalanceModel {
    private String playerId;
    private String addonId;
    private int ownedCount;
    private int usedCount;

    public String getPlayerId() {
        return playerId;
    }

    public String getAddonId() {
        return addonId;
    }

    public int getOwnedCount() {
        return ownedCount;
    }

    public int getUsedCount() {
        return usedCount;
    }
}
