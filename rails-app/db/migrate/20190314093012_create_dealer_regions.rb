class CreateDealerRegions < ActiveRecord::Migration[5.2]
  def change
    create_table :dealer_regions do |t|
      t.string :code, null: false
      t.string :name, null: false
      t.timestamps
    end
    add_index :dealer_regions, :code, unique: true
  end
end
