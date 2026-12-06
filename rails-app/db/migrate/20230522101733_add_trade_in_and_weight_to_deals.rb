class AddTradeInAndWeightToDeals < ActiveRecord::Migration[7.0]
  def change
    add_column :deals, :trade_in_cents, :bigint
    add_column :deals, :curb_weight_kg, :integer
  end
end
