class CreateDeals < ActiveRecord::Migration[5.2]
  def change
    create_table :deals do |t|
      t.references :dealer_region, null: false, foreign_key: true
      t.string :deal_number, null: false
      t.string :vin, null: false
      t.string :model, null: false
      t.boolean :new_vehicle, null: false, default: true
      t.bigint :price_cents, null: false
      t.datetime :delivered_at, null: false
      t.string :jurisdiction_code, limit: 2, null: false
      t.string :status, null: false, default: "delivered"
      t.timestamps
    end
    add_index :deals, :deal_number, unique: true
    add_index :deals, :vin
  end
end
