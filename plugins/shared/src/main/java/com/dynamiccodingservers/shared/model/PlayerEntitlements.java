package com.dynamiccodingservers.shared.model;

import java.util.List;

public final class PlayerEntitlements {
    private RankModel rank;
    private List<AddonBalanceModel> addons;

    public RankModel getRank() {
        return rank;
    }

    public List<AddonBalanceModel> getAddons() {
        return addons;
    }
}
